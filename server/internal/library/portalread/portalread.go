// Package portalread 让官网的匿名访问不会压垮数据库。官网任何人都能打开，来源 IP 很多时按 IP 的限流挡不住，
// 每次访问都查库会把数据库连接占满，后台和任务也跟着不可用。这里做两件事：
//
//   - 公开内容查一次后放在本进程内存里，短时间内的访问不再查库；同一内容同时有很多人要时只查一次。
//   - 官网同时查库的数量有上限，超过的短暂排队，排不上就返回 ErrBusy（503）。挡住缓存挡不住的请求，例如不停换搜索词。
//
// 只给官网的匿名公开内容用。后台、会员、任务和 Agent 不经过这里，查库不受影响。
package portalread

import (
	"context"
	"encoding/json"
	"errors"
	"sync/atomic"
	"time"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"golang.org/x/sync/singleflight"

	"vogo/internal/library/inputerror"
)

const (
	// entryTTL 是内容在内存里最多保留多久。后台保存后按版本号立即失效，这个时间只兜底没有通知到的变化
	// （租户到期、直接改库、新绑定的域名），也就是访客最多看到多久的旧内容。
	entryTTL = time.Minute
	// maxCacheBytes 是每个 Server 进程用于官网内容的内存上限，满了先丢最久没用的。一篇文档通常几 KB，能放下上万篇。
	maxCacheBytes = 64 << 20
	// maxConcurrentLoads 是每个 Server 进程里官网同时查库的上限。每次查库基本占一个连接，20 个约占数据库默认
	// 100 个连接的五分之一，其余留给后台和任务；多个 Server 时要乘以进程数核对。
	maxConcurrentLoads = 20
	// loadWait 是查库名额用完时最多排队多久。
	loadWait = 2 * time.Second
	// loadTimeout 是一次查库的总时限。公开内容正常在毫秒级查完；时限太长时，少数很慢的查询就能长时间占住全部名额。
	loadTimeout = 10 * time.Second
	// maxKeyLength 是缓存键的长度上限，更长的（异常的别名、域名）不缓存。
	maxKeyLength = 512
	// busyLogInterval 是「名额用完」日志的最短间隔：被刷时拒绝的数量很大，逐条记录会放大成日志洪水。
	busyLogInterval = 10 * time.Second
)

// ErrBusy 表示官网的查库名额已用完，排队也没等到。
var ErrBusy = inputerror.New(gcode.CodeServerBusy.Code(), "content.portal_busy")

// Loaded 是一次查库的结果。Version 是查内容之前读到的租户内容版本；Cacheable 为 false 时只返回给这次的访客，不放进缓存。
type Loaded[T any] struct {
	Value     T
	TenantID  string
	Version   string
	Cacheable bool
}

type limits struct {
	ttl     time.Duration
	bytes   int
	loads   int
	wait    time.Duration
	timeout time.Duration
}

type reader struct {
	limits  limits
	store   *store
	flights singleflight.Group
	slots   chan struct{}
	now     func() time.Time
	version func(ctx context.Context, tenantID string) (string, bool)

	rejected atomic.Int64
	loggedAt atomic.Int64
}

func newReader(limits limits) *reader {
	return &reader{
		limits: limits, store: newStore(limits.bytes), slots: make(chan struct{}, limits.loads),
		now: time.Now, version: watcher.current,
	}
}

var shared = newReader(limits{
	ttl: entryTTL, bytes: maxCacheBytes, loads: maxConcurrentLoads, wait: loadWait, timeout: loadTimeout,
})

// Read 返回 key 对应的公开内容，内存里没有时用 load 查库。key 要包含决定结果的全部参数；为空时不缓存、不合并，
// 只受同时查库的上限约束。返回值由多个请求共用，调用方不能修改。
func Read[T any](ctx context.Context, key string, load func(context.Context) (Loaded[T], error)) (T, error) {
	return readFrom(ctx, shared, key, load)
}

func readFrom[T any](ctx context.Context, r *reader, key string, load func(context.Context) (Loaded[T], error)) (T, error) {
	var zero T
	if key == "" || len(key) > maxKeyLength {
		loadCtx, cancel := context.WithTimeout(ctx, r.limits.timeout)
		defer cancel()
		if err := r.acquire(loadCtx); err != nil {
			return zero, err
		}
		defer r.release()
		loaded, err := load(loadCtx)
		return loaded.Value, err
	}
	if cached, ok := r.fresh(ctx, key); ok {
		if value, ok := cached.(T); ok {
			return value, nil
		}
	}
	result := r.flights.DoChan(key, func() (value any, err error) {
		// 这里在独立的 goroutine 里执行，框架接不住 panic，不接会让整个 Server 退出。
		defer func() {
			if reason := recover(); reason != nil {
				value, err = zero, gerror.Newf("读取官网内容时发生异常：%v", reason)
			}
		}()
		// 查库不随第一个访客断开而取消，其他人可能在等同一份。
		loadCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), r.limits.timeout)
		defer cancel()
		if err := r.acquire(loadCtx); err != nil {
			return zero, err
		}
		defer r.release()
		loaded, err := load(loadCtx)
		if err != nil {
			return zero, err
		}
		if loaded.Cacheable {
			r.keep(key, loaded.Value, loaded.TenantID, loaded.Version)
		}
		return loaded.Value, nil
	})
	select {
	case <-ctx.Done():
		return zero, ctx.Err()
	case done := <-result:
		if done.Err != nil {
			return zero, done.Err
		}
		return done.Val.(T), nil
	}
}

// fresh 返回没有过期、租户内容也没有变过的缓存。
func (r *reader) fresh(ctx context.Context, key string) (any, bool) {
	cached, ok := r.store.get(key)
	if !ok || !r.now().Before(cached.expires) {
		return nil, false
	}
	version, ok := r.version(ctx, cached.tenantID)
	return cached.value, ok && version == cached.version
}

func (r *reader) keep(key string, value any, tenantID, version string) {
	raw, err := json.Marshal(value)
	if err != nil {
		return // 只用来估算占用的内存，算不出大小的不缓存。
	}
	r.store.put(key, entry{
		value: value, size: len(raw) + len(key), tenantID: tenantID, version: version, expires: r.now().Add(r.limits.ttl),
	})
}

func (r *reader) acquire(ctx context.Context) error {
	select {
	case r.slots <- struct{}{}:
		return nil
	default:
	}
	timer := time.NewTimer(r.limits.wait)
	defer timer.Stop()
	select {
	case r.slots <- struct{}{}:
		return nil
	case <-timer.C:
		r.logBusy(ctx)
		return ErrBusy
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (r *reader) release() { <-r.slots }

// logBusy 合并记录拒绝的次数，每 busyLogInterval 最多一条。
func (r *reader) logBusy(ctx context.Context) {
	r.rejected.Add(1)
	now, last := r.now().UnixNano(), r.loggedAt.Load()
	if now-last < int64(busyLogInterval) || !r.loggedAt.CompareAndSwap(last, now) {
		return
	}
	g.Log().Warningf(ctx, "官网查库名额已用完，拒绝了 %d 个请求 limit=%d", r.rejected.Swap(0), r.limits.loads)
}

// IsBusy 判断请求是不是因为官网查库名额用完被拒绝。
func IsBusy(err error) bool { return errors.Is(err, ErrBusy) }
