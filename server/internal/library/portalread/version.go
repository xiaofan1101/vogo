package portalread

import (
	"context"
	"sync"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/util/guid"
	"golang.org/x/sync/singleflight"

	"vogo/internal/consts"
	"vogo/internal/library/safelog"
)

const (
	// versionPrefix 存平台和各租户的官网内容版本，内容变化时换一个新值，各 Server 内存里旧版本的内容随即不再使用。
	versionPrefix = "vogo:portal:content-version:"
	// versionTTL 只需要远长于 entryTTL：键过期（变回没有版本）时，更早按「没有版本」存下的内容早已过期。
	versionTTL = 24 * time.Hour
	// versionCheckInterval 是每个租户隔多久到 Redis 核对一次版本。每次访问都核对时，官网的流量会原样压到 Redis 上，
	// 后台的登录会话也在用它；隔一秒核对，后台保存后其他 Server 最多晚一秒更新。
	versionCheckInterval = time.Second
)

type knownVersion struct {
	value     string
	checkedAt time.Time
}

// versionWatcher 记住各租户最近一次核对到的版本。
type versionWatcher struct {
	mu      sync.Mutex
	known   map[string]knownVersion
	now     func() time.Time
	fetch   func(ctx context.Context, tenantID string) (string, bool)
	flights singleflight.Group
}

func newVersionWatcher(fetch func(ctx context.Context, tenantID string) (string, bool)) *versionWatcher {
	return &versionWatcher{known: map[string]knownVersion{}, now: time.Now, fetch: fetch}
}

var watcher = newVersionWatcher(Version)

// current 返回租户的版本，versionCheckInterval 内直接用上次核对到的。Redis 暂时连不上时继续用上次的，
// 官网照常从内存返回（内容自己最多保留 entryTTL），不会因此全部压到数据库；从没核对到过时返回 false。
func (w *versionWatcher) current(ctx context.Context, tenantID string) (string, bool) {
	w.mu.Lock()
	known, ok := w.known[tenantID]
	w.mu.Unlock()
	if ok && w.now().Sub(known.checkedAt) < versionCheckInterval {
		return known.value, true
	}
	// 到了核对时间时，同一租户的众多访问只核对一次；不随某一个访客断开而取消。
	fetched, _, _ := w.flights.Do(tenantID, func() (any, error) {
		value, fresh := w.fetch(context.WithoutCancel(ctx), tenantID)
		if !fresh {
			if !ok {
				return knownVersion{}, nil
			}
			value = known.value
		}
		result := knownVersion{value: value, checkedAt: w.now()}
		w.mu.Lock()
		w.known[tenantID] = result
		w.mu.Unlock()
		return result, nil
	})
	result := fetched.(knownVersion)
	return result.value, !result.checkedAt.IsZero()
}

// forget 让本进程下一次访问立即核对版本。平台的变化影响所有租户，全部忘掉。
func (w *versionWatcher) forget(tenantID string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if tenantID == consts.DefaultTenantId {
		clear(w.known)
		return
	}
	delete(w.known, tenantID)
}

// Version 返回租户当前的官网内容版本。租户继承平台的品牌、页脚和协议，所以平台的版本也算在内。Redis 不可用时返回 false。
func Version(ctx context.Context, tenantID string) (string, bool) {
	keys := []string{versionPrefix + consts.DefaultTenantId}
	if tenantID != consts.DefaultTenantId {
		keys = append(keys, versionPrefix+tenantID)
	}
	versions, err := g.Redis().MGet(ctx, keys...)
	if err != nil {
		g.Log().Warningf(ctx, "读取官网内容版本失败 error=%s", safelog.DiagnosticError(err))
		return "", false
	}
	version := ""
	for _, key := range keys {
		version += versions[key].String() + "|"
	}
	return version, true
}

// Invalidate 让租户的官网内容缓存失效：本进程立即生效，其他 Server 最多晚 versionCheckInterval。
// 影响官网显示的写入提交后调用；平台的变化影响所有租户。失败时只记日志：旧内容最多再显示 entryTTL。
func Invalidate(ctx context.Context, tenantID string) {
	defer watcher.forget(tenantID)
	if err := g.Redis().SetEX(ctx, versionPrefix+tenantID, guid.S(), int64(versionTTL.Seconds())); err != nil {
		g.Log().Warningf(ctx, "更新官网内容版本失败 tenant=%s error=%s", tenantID, safelog.DiagnosticError(err))
	}
}
