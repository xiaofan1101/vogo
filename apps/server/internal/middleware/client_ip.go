package middleware

import (
	"context"
	"net/http"
	"sync"
	"sync/atomic"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/clientip"
	"vogo/internal/library/safelog"
	systemconfig "vogo/internal/service/system/config"
)

var (
	clientIPResolver      atomic.Pointer[clientip.Resolver]
	configureClientIPOnce sync.Once
)

// ConfigureClientIP 按后台「系统配置」的可信代理（只有平台能改）建立客户端 IP 解析器，之后值变化时重建，不用重启。
// 在开始处理请求前调用：这时还没读到库里的值，先按默认值（不信任任何代理）建立，ApplyRuntime 读到库里的值后再按它重建。
// 多次调用只登记一次。
func ConfigureClientIP(ctx context.Context) {
	configureClientIPOnce.Do(func() {
		configSvc.OnPlatformRuntimeChange(ctx, []string{systemconfig.TrustedProxyCIDRsKey}, applyTrustedProxies)
	})
}

// applyTrustedProxies 按可信代理的当前值重建解析器。值保存时已校验；库里的值仍无效时（例如从旧备份恢复）沿用当前解析器
// 并记警告，不让服务因此停下。
func applyTrustedProxies(ctx context.Context) {
	resolver, err := clientip.New(configSvc.PlatformRuntimeLines(systemconfig.TrustedProxyCIDRsKey))
	if err != nil {
		g.Log().Warningf(ctx, "后台配置的可信代理无效，沿用当前设置 error=%s", safelog.DiagnosticError(err))
		return
	}
	clientIPResolver.Store(resolver)
}

// RequestScheme 返回客户端访问使用的协议（http 或 https）：只认直连 TLS 或可信代理（与客户端 IP 同一份可信代理设置）
// 写入的 X-Forwarded-Proto，直连客户端自带的转发头不生效。
func RequestScheme(request *http.Request) string {
	return clientIPResolver.Load().Scheme(request)
}

var configSvc = systemconfig.New()
