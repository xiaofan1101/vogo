package middleware

import (
	"context"
	"net/http/httptest"
	"testing"
)

func TestTrustedProxyEnvironmentAndExplicitEmptyOverride(t *testing.T) {
	previous := clientIPResolver.Load()
	t.Cleanup(func() { clientIPResolver.Store(previous) })
	request := httptest.NewRequest("GET", "http://local", nil)
	request.RemoteAddr = "10.0.0.1:1234"
	request.Header.Set("X-Forwarded-For", "192.0.2.1")
	t.Setenv("VOGO_TRUSTED_PROXY_CIDRS", "10.0.0.0/24")
	if err := ConfigureClientIP(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := clientIPResolver.Load().Resolve(request); got != "192.0.2.1" {
		t.Fatal(got)
	}
	t.Setenv("VOGO_TRUSTED_PROXY_CIDRS", "")
	if err := ConfigureClientIP(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := clientIPResolver.Load().Resolve(request); got != "10.0.0.1" {
		t.Fatal(got)
	}
	t.Setenv("VOGO_TRUSTED_PROXY_CIDRS", "0.0.0.0/0")
	if err := ConfigureClientIP(context.Background()); err == nil {
		t.Fatal("invalid trust must fail startup")
	}
}

// 协议判断与客户端 IP 共用可信代理配置：没有配置可信代理时，任何来源的 X-Forwarded-Proto 都不生效。
func TestRequestSchemeUsesTheTrustedProxyConfiguration(t *testing.T) {
	previous := clientIPResolver.Load()
	t.Cleanup(func() { clientIPResolver.Store(previous) })
	request := httptest.NewRequest("GET", "http://local", nil)
	request.RemoteAddr = "10.0.0.1:1234"
	request.Header.Set("X-Forwarded-Proto", "https")
	t.Setenv("VOGO_TRUSTED_PROXY_CIDRS", "10.0.0.0/24")
	if err := ConfigureClientIP(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := RequestScheme(request); got != "https" {
		t.Fatalf("trusted proxy scheme = %q, want https", got)
	}
	t.Setenv("VOGO_TRUSTED_PROXY_CIDRS", "")
	if err := ConfigureClientIP(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := RequestScheme(request); got != "http" {
		t.Fatalf("untrusted forwarded proto must be ignored, got %q", got)
	}
}
