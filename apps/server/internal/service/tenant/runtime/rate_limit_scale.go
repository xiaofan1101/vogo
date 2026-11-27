package runtime

import (
	"context"
	"sync"
	"time"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/dao"
	"vogo/internal/dbmodel"
	"vogo/internal/model/do"
	"vogo/internal/security/ratelimit"
	"vogo/internal/security/safelog"
)

// RateLimitScaleQuotaKey 是租户后台限流倍率的配额项：租户每类后台请求的租户额度 = 每账号额度 × 倍率（见 ratelimit.TenantLimit）。
// 没有覆盖值时按 ratelimit.DefaultTenantScale；它不来自套餐，套餐表没有对应的列。
const RateLimitScaleQuotaKey = "rate_limit_scale"

const (
	// rateLimitScaleCacheTTL 倍率在每个进程缓存 60 秒：后台每个请求都要用到倍率，不能每次查库；平台保存配额后本进程立即失效，
	// 其他实例最多晚一个 TTL 生效。
	rateLimitScaleCacheTTL = 60 * time.Second
	// rateLimitScaleFailureTTL 查询失败时按默认倍率缓存 5 秒：数据库故障期间不让每个后台请求都去查库、记告警，恢复后很快重新读取。
	rateLimitScaleFailureTTL = 5 * time.Second
	// rateLimitScaleCacheMaxEntries 最多缓存 1 万个租户（每条约百字节，合计约 1 MB）。租户 ID 来自已认证的令牌，正常远少于此；
	// 满了先清过期条目，仍然满就淘汰任意一条，缓存大小始终有界。
	rateLimitScaleCacheMaxEntries = 10_000
)

// rateLimitScaleLoadFunc 读取租户的倍率覆盖值；found 为 false 表示没有配置。
type rateLimitScaleLoadFunc func(ctx context.Context, tenantID string) (value int64, found bool, err error)

var rateLimitScales = newRateLimitScaleCache(loadRateLimitScale, rateLimitScaleCacheTTL, rateLimitScaleFailureTTL, rateLimitScaleCacheMaxEntries)

// RateLimitScale 返回租户的后台限流倍率：租户配额覆盖值优先，没有配置时为 ratelimit.DefaultTenantScale。查询失败时同样按默认倍率，
// 不放行也不报错。结果在本进程缓存 rateLimitScaleCacheTTL。
func (s *sTenantRuntime) RateLimitScale(ctx context.Context, tenantID string) int {
	return rateLimitScales.get(ctx, tenantID)
}

// InvalidateRateLimitScale 清掉本进程缓存的租户倍率，保存配额并提交后调用；其他实例最多晚 rateLimitScaleCacheTTL 生效。
func (s *sTenantRuntime) InvalidateRateLimitScale(tenantID string) {
	rateLimitScales.invalidate(tenantID)
}

func loadRateLimitScale(ctx context.Context, tenantID string) (int64, bool, error) {
	value, err := dbmodel.Public(ctx, dao.TenantQuota).
		Where(do.TenantQuota{TenantId: tenantID, QuotaKey: RateLimitScaleQuotaKey}).
		Value(dao.TenantQuota.Columns().QuotaValue)
	if err != nil || value.IsNil() {
		return 0, false, err
	}
	return value.Int64(), true, nil
}

// rateLimitScaleCache 是按租户缓存的倍率，带 TTL 和条目上限。
type rateLimitScaleCache struct {
	load            rateLimitScaleLoadFunc
	now             func() time.Time
	ttl, failureTTL time.Duration
	maxEntries      int

	mu      sync.Mutex
	entries map[string]rateLimitScaleEntry
	// generation 每次失效加一。查询开始后发生过失效时，查询可能读到保存前的旧值，结果只返回给本次请求、不写回缓存。
	generation uint64
}

type rateLimitScaleEntry struct {
	scale     int
	expiresAt time.Time
}

func newRateLimitScaleCache(load rateLimitScaleLoadFunc, ttl, failureTTL time.Duration, maxEntries int) *rateLimitScaleCache {
	return &rateLimitScaleCache{
		load: load, now: time.Now, ttl: ttl, failureTTL: failureTTL, maxEntries: maxEntries,
		entries: make(map[string]rateLimitScaleEntry),
	}
}

func (c *rateLimitScaleCache) get(ctx context.Context, tenantID string) int {
	now := c.now()
	c.mu.Lock()
	entry, ok := c.entries[tenantID]
	generation := c.generation
	c.mu.Unlock()
	if ok && now.Before(entry.expiresAt) {
		return entry.scale
	}
	value, found, err := c.load(ctx, tenantID)
	if err != nil {
		if ctx.Err() != nil {
			// 请求已经取消，查询失败不代表数据库故障，不缓存。
			return ratelimit.DefaultTenantScale
		}
		g.Log().Warningf(ctx, "读取租户后台限流倍率失败，按默认倍率计数 tenant=%s scale=%d error=%s", tenantID, ratelimit.DefaultTenantScale, safelog.DiagnosticError(err))
		c.store(tenantID, rateLimitScaleEntry{scale: ratelimit.DefaultTenantScale, expiresAt: now.Add(c.failureTTL)}, generation)
		return ratelimit.DefaultTenantScale
	}
	scale := ratelimit.DefaultTenantScale
	if found {
		scale = ratelimit.NormalizeTenantScale(value)
	}
	c.store(tenantID, rateLimitScaleEntry{scale: scale, expiresAt: now.Add(c.ttl)}, generation)
	return scale
}

// store 写入查询结果；查询期间发生过失效时丢弃。表满时先清过期条目，仍然满就淘汰任意一条。
func (c *rateLimitScaleCache) store(tenantID string, entry rateLimitScaleEntry, generation uint64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if generation != c.generation {
		return
	}
	if _, tracked := c.entries[tenantID]; !tracked && len(c.entries) >= c.maxEntries {
		c.evictLocked()
	}
	c.entries[tenantID] = entry
}

func (c *rateLimitScaleCache) evictLocked() {
	now := c.now()
	for tenantID, entry := range c.entries {
		if !now.Before(entry.expiresAt) {
			delete(c.entries, tenantID)
		}
	}
	for tenantID := range c.entries {
		if len(c.entries) < c.maxEntries {
			return
		}
		delete(c.entries, tenantID)
	}
}

func (c *rateLimitScaleCache) invalidate(tenantID string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.entries, tenantID)
	c.generation++
}
