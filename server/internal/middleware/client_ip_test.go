package middleware

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"vogo/internal/library/requestorigin"
	systemconfig "vogo/internal/service/system/config"
)

// useTrustedProxyCidrs 登记可信代理（只登记一次），再把后台配置的可信代理换成 cidrs，测试结束恢复。
func useTrustedProxyCidrs(t *testing.T, cidrs ...string) {
	t.Helper()
	ctx := context.Background()
	ConfigureClientIP(ctx)
	t.Cleanup(systemconfig.SetPlatformRuntimeValuesForTest(ctx, map[string]string{systemconfig.TrustedProxyCIDRsKey: strings.Join(cidrs, "\n")}))
}

// 只信任后台配置的代理网段：来自可信代理的 X-Forwarded-For 才生效；没有配置时不信任任何代理。改了后台的值不用重启就生效；
// 库里的值无效（例如从旧备份恢复的信任所有地址）时沿用当前设置，服务照常运行。
func TestTrustedProxyConfiguration(t *testing.T) {
	request := httptest.NewRequest("GET", "http://local", nil)
	request.RemoteAddr = "10.0.0.1:1234"
	request.Header.Set("X-Forwarded-For", "192.0.2.1")
	useTrustedProxyCidrs(t, "10.0.0.0/24")
	if got := clientIPResolver.Load().Resolve(request); got != "192.0.2.1" {
		t.Fatalf("a trusted proxy's X-Forwarded-For must be used, got %q", got)
	}
	useTrustedProxyCidrs(t)
	if got := clientIPResolver.Load().Resolve(request); got != "10.0.0.1" {
		t.Fatalf("without trusted proxies the direct peer must be used, got %q", got)
	}
	useTrustedProxyCidrs(t, "10.0.0.0/24")
	useTrustedProxyCidrs(t, "0.0.0.0/0")
	if got := clientIPResolver.Load().Resolve(request); got != "192.0.2.1" {
		t.Fatalf("an invalid stored value must keep the current trusted proxies, got %q", got)
	}
}

// 协议判断与客户端 IP 共用可信代理设置：没有配置可信代理时，任何来源的 X-Forwarded-Proto 都不生效。
func TestRequestSchemeUsesTheTrustedProxyConfiguration(t *testing.T) {
	request := httptest.NewRequest("GET", "http://local", nil)
	request.RemoteAddr = "10.0.0.1:1234"
	request.Header.Set("X-Forwarded-Proto", "https")
	request.Header.Set("Origin", "https://local")
	useTrustedProxyCidrs(t, "10.0.0.0/24")
	if got := RequestScheme(request); got != "https" || !requestorigin.IsSameOrigin(request.WithContext(requestorigin.WithRequestScheme(request.Context(), got))) {
		t.Fatalf("trusted proxy scheme = %q, want https", got)
	}
	useTrustedProxyCidrs(t)
	if got := RequestScheme(request); got != "http" || requestorigin.IsSameOrigin(request) || requestorigin.IsSameOrigin(request.WithContext(requestorigin.WithRequestScheme(request.Context(), got))) {
		t.Fatalf("untrusted forwarded proto must be ignored, got %q", got)
	}
}
