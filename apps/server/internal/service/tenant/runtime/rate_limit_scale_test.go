package runtime

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"vogo/internal/security/ratelimit"
)

// stubScaleLoader 按租户返回预设的倍率覆盖值，并记录查询次数。
type stubScaleLoader struct {
	values map[string]int64
	err    error
	calls  atomic.Int32
}

func (s *stubScaleLoader) load(_ context.Context, tenantID string) (int64, bool, error) {
	s.calls.Add(1)
	if s.err != nil {
		return 0, false, s.err
	}
	value, ok := s.values[tenantID]
	return value, ok, nil
}

// newTestScaleCache 创建使用固定时钟的倍率缓存，返回推进时钟的函数。
func newTestScaleCache(loader func(context.Context, string) (int64, bool, error), maxEntries int) (*rateLimitScaleCache, func(time.Duration)) {
	cache := newRateLimitScaleCache(loader, rateLimitScaleCacheTTL, rateLimitScaleFailureTTL, maxEntries)
	now := time.Unix(1_700_000_000, 0)
	cache.now = func() time.Time { return now }
	return cache, func(d time.Duration) { now = now.Add(d) }
}

// 没有配置倍率时按默认倍率，与原来写死的租户额度一致；绕过保存校验的越界值按上下限归一。
func TestRateLimitScaleDefaultsAndNormalizesStoredValues(t *testing.T) {
	loader := &stubScaleLoader{values: map[string]int64{"t_big": 50, "t_zero": 0, "t_huge": 5000}}
	cache, _ := newTestScaleCache(loader.load, rateLimitScaleCacheMaxEntries)
	for tenant, want := range map[string]int{
		"t_none": ratelimit.DefaultTenantScale, "t_big": 50, "t_zero": ratelimit.DefaultTenantScale, "t_huge": ratelimit.MaxTenantScale,
	} {
		if got := cache.get(context.Background(), tenant); got != want {
			t.Fatalf("%s: scale %d, want %d", tenant, got, want)
		}
	}
}

// 倍率在 TTL 内只查一次库，过期后重新读取新值。
func TestRateLimitScaleIsCachedUntilItExpires(t *testing.T) {
	loader := &stubScaleLoader{values: map[string]int64{"t1": 20}}
	cache, advance := newTestScaleCache(loader.load, rateLimitScaleCacheMaxEntries)
	for range 3 {
		if got := cache.get(context.Background(), "t1"); got != 20 {
			t.Fatalf("scale %d, want 20", got)
		}
	}
	if calls := loader.calls.Load(); calls != 1 {
		t.Fatalf("a cached scale must not be reloaded inside its TTL, got %d loads", calls)
	}
	loader.values["t1"] = 30
	advance(rateLimitScaleCacheTTL - time.Second)
	if got := cache.get(context.Background(), "t1"); got != 20 {
		t.Fatalf("the cached scale must be used until it expires, got %d", got)
	}
	advance(time.Second)
	if got := cache.get(context.Background(), "t1"); got != 30 || loader.calls.Load() != 2 {
		t.Fatalf("an expired scale must be reloaded, got %d after %d loads", got, loader.calls.Load())
	}
}

// 保存配额后本进程立即失效：下一次请求重新读取，不等 TTL。
func TestRateLimitScaleInvalidationReloadsImmediately(t *testing.T) {
	loader := &stubScaleLoader{values: map[string]int64{"t1": 20, "t2": 40}}
	cache, _ := newTestScaleCache(loader.load, rateLimitScaleCacheMaxEntries)
	cache.get(context.Background(), "t1")
	cache.get(context.Background(), "t2")
	loader.values["t1"], loader.values["t2"] = 25, 45
	cache.invalidate("t1")
	if got := cache.get(context.Background(), "t1"); got != 25 {
		t.Fatalf("an invalidated scale must be reloaded, got %d", got)
	}
	if got := cache.get(context.Background(), "t2"); got != 40 {
		t.Fatalf("invalidating one tenant must keep the others cached, got %d", got)
	}
}

// 失效时正在进行的查询可能读到保存前的旧值，它的结果不能写回缓存，否则旧倍率会再用一个 TTL。
func TestRateLimitScaleInvalidationDiscardsAnInFlightLoad(t *testing.T) {
	var cache *rateLimitScaleCache
	var stale atomic.Bool
	stale.Store(true)
	loader := func(context.Context, string) (int64, bool, error) {
		if stale.Load() {
			stale.Store(false)
			cache.invalidate("t1") // 查询期间平台保存了新倍率
			return 20, true, nil
		}
		return 80, true, nil
	}
	cache, _ = newTestScaleCache(loader, rateLimitScaleCacheMaxEntries)
	if got := cache.get(context.Background(), "t1"); got != 20 {
		t.Fatalf("the in-flight result is still returned to its own request, got %d", got)
	}
	if got := cache.get(context.Background(), "t1"); got != 80 {
		t.Fatalf("a load that raced with an invalidation must not be cached, got %d", got)
	}
}

// 查询失败时按默认倍率计数（不放行、不报错），并在短时间内不再查库；请求自己取消导致的失败不缓存。
func TestRateLimitScaleFallsBackToDefaultWhenLoadFails(t *testing.T) {
	loader := &stubScaleLoader{err: errors.New("database down")}
	cache, advance := newTestScaleCache(loader.load, rateLimitScaleCacheMaxEntries)
	for range 3 {
		if got := cache.get(context.Background(), "t1"); got != ratelimit.DefaultTenantScale {
			t.Fatalf("a failed load must fall back to the default scale, got %d", got)
		}
	}
	if calls := loader.calls.Load(); calls != 1 {
		t.Fatalf("a failed load must not be retried on every request, got %d loads", calls)
	}
	loader.err, loader.values = nil, map[string]int64{"t1": 60}
	advance(rateLimitScaleFailureTTL)
	if got := cache.get(context.Background(), "t1"); got != 60 {
		t.Fatalf("the scale must be reloaded once the failure expires, got %d", got)
	}

	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	loader.err = context.Canceled
	if got := cache.get(canceled, "t2"); got != ratelimit.DefaultTenantScale {
		t.Fatalf("a canceled load must fall back to the default scale, got %d", got)
	}
	loader.err, loader.values["t2"] = nil, 70
	if got := cache.get(context.Background(), "t2"); got != 70 {
		t.Fatalf("a failure caused by a canceled request must not be cached, got %d", got)
	}
}

// 缓存条目有上限：大量租户 ID 进来时先清过期条目，仍然满就淘汰一条，表的大小始终不超过上限。
func TestRateLimitScaleCacheIsBounded(t *testing.T) {
	const maxEntries = 4
	loader := &stubScaleLoader{values: map[string]int64{}}
	cache, advance := newTestScaleCache(loader.load, maxEntries)
	for i := range 3 * maxEntries {
		cache.get(context.Background(), fmt.Sprintf("t_%d", i))
		if size := len(cache.entries); size > maxEntries {
			t.Fatalf("the cache holds %d entries, limit %d", size, maxEntries)
		}
	}
	advance(rateLimitScaleCacheTTL)
	cache.get(context.Background(), "t_fresh")
	if size := len(cache.entries); size != 1 {
		t.Fatalf("expired entries must be swept before evicting live ones, got %d entries", size)
	}
}
