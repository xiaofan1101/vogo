package config

import (
	"context"
	"sync"
	"time"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/security/ipallowlist"
	"vogo/internal/security/safelog"
)

// ipBlocklistRefreshInterval 是每台服务重新读取全局 IP 黑名单的间隔：别的服务器上保存的名单最迟这么久后生效。
const ipBlocklistRefreshInterval = 10 * time.Second

var ipBlocklistCache struct {
	sync.Mutex
	list     ipallowlist.List
	loadedAt time.Time
	loading  bool
}

// IPBlocklist 返回全局 IP 黑名单，供每个请求的拦截中间件使用。每台服务最多每 10 秒读一次平台配置，本机保存时立即刷新；
// 只有一个请求负责重新读取，读取在锁外进行，其他请求继续用当前名单，数据库变慢时不会让所有请求排队。
// 读取或解析失败时沿用上一次的名单，从未读到时不拦截：名单读不到时不能把所有人挡在外面。
func (s *sConfig) IPBlocklist(ctx context.Context) ipallowlist.List {
	ipBlocklistCache.Lock()
	current := ipBlocklistCache.list
	fresh := !ipBlocklistCache.loadedAt.IsZero() && time.Since(ipBlocklistCache.loadedAt) < ipBlocklistRefreshInterval
	if fresh || ipBlocklistCache.loading {
		ipBlocklistCache.Unlock()
		return current
	}
	ipBlocklistCache.loading = true
	ipBlocklistCache.Unlock()

	list, err := s.loadIPBlocklist(ctx)

	ipBlocklistCache.Lock()
	defer ipBlocklistCache.Unlock()
	if err != nil {
		g.Log().Warningf(ctx, "读取全局 IP 黑名单失败，沿用当前名单 error=%s", safelog.DiagnosticError(err))
	} else {
		ipBlocklistCache.list = list
	}
	ipBlocklistCache.loadedAt = time.Now()
	ipBlocklistCache.loading = false
	return ipBlocklistCache.list
}

func (s *sConfig) loadIPBlocklist(ctx context.Context) (ipallowlist.List, error) {
	platform, err := s.platformValues(ctx, []string{IPBlocklistKey})
	if err != nil {
		return ipallowlist.List{}, err
	}
	return ipallowlist.Parse(platform[IPBlocklistKey])
}

// refreshIPBlocklist 让下一次读取重新加载名单。
func refreshIPBlocklist() {
	ipBlocklistCache.Lock()
	ipBlocklistCache.loadedAt = time.Time{}
	ipBlocklistCache.Unlock()
}
