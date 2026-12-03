package middleware

import (
	"context"
	"github.com/gogf/gf/v2/frame/g"
	"net/http"
	"os"
	"strings"
	"sync/atomic"
	"vogo/internal/security/clientip"
)

var clientIPResolver atomic.Pointer[clientip.Resolver]

// ConfigureClientIP validates deployment trust at startup, before serving traffic.
// An empty allowlist (including an explicitly empty env value) trusts no proxies.
func ConfigureClientIP(ctx context.Context) error {
	var cidrs []string
	if raw, ok := os.LookupEnv("VOGO_TRUSTED_PROXY_CIDRS"); ok {
		if strings.TrimSpace(raw) != "" {
			cidrs = strings.Split(raw, ",")
		}
	} else {
		value, err := g.Cfg().Get(ctx, "server.trustedProxyCidrs", []string{})
		if err != nil {
			return err
		}
		cidrs = value.Strings()
	}
	resolver, err := clientip.New(cidrs)
	if err != nil {
		return err
	}
	clientIPResolver.Store(resolver)
	return nil
}

// RequestScheme 返回客户端访问使用的协议（http 或 https）：只认直连 TLS 或可信代理（与客户端 IP 同一份 CIDR 配置）
// 写入的 X-Forwarded-Proto，直连客户端自带的转发头不生效。
func RequestScheme(request *http.Request) string {
	return clientIPResolver.Load().Scheme(request)
}
