package requestorigin

import (
	"context"
	"net/http/httptest"
	"testing"

	"github.com/gogf/gf/v2/util/gmode"
)

// useMode 把运行模式换成 mode，测试结束恢复。
func useMode(t *testing.T, mode string) {
	t.Helper()
	previous := gmode.Mode()
	gmode.Set(mode)
	t.Cleanup(func() { gmode.Set(previous) })
}

// useOrigins 把后台配置的跨域白名单换成 origins，测试结束恢复。
func useOrigins(t *testing.T, origins ...string) {
	t.Helper()
	ctx := context.Background()
	previous := ConfiguredOrigins()
	SetConfiguredOrigins(ctx, origins)
	t.Cleanup(func() { SetConfiguredOrigins(ctx, previous) })
}

func TestIsTrustedOriginRequiresExactOriginOrSameOrigin(t *testing.T) {
	useMode(t, gmode.PRODUCT)
	useOrigins(t, "https://console.example.com", "*", "https://console.example.com/path")
	tests := []struct {
		name   string
		origin string
		host   string
		scheme string
		want   bool
	}{
		{name: "same origin", origin: "https://portal.example.com", host: "portal.example.com", scheme: "https", want: true},
		{name: "configured origin", origin: "https://console.example.com", host: "api.example.com", scheme: "https", want: true},
		{name: "host suffix attack", origin: "https://console.example.com.evil.test", host: "api.example.com", scheme: "https", want: false},
		{name: "scheme mismatch", origin: "http://console.example.com", host: "api.example.com", scheme: "https", want: false},
		{name: "port mismatch", origin: "https://console.example.com:444", host: "api.example.com", scheme: "https", want: false},
		{name: "wildcard configuration is not trusted", origin: "https://evil.test", host: "api.example.com", scheme: "https", want: false},
		{name: "origin with path is invalid", origin: "https://console.example.com/path", host: "api.example.com", scheme: "https", want: false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := isTrustedOrigin(test.origin, test.host, test.scheme); got != test.want {
				t.Fatalf("isTrustedOrigin() = %v, want %v", got, test.want)
			}
		})
	}
}

func TestIsValidBrowserOriginRejectsMissingAndOpaqueOrigins(t *testing.T) {
	useOrigins(t)
	for _, origin := range []string{"", "null", "file://", "https://example.com\r\nX-Fake: value"} {
		if isTrustedOrigin(origin, "example.com", "https") {
			t.Fatalf("untrusted browser origin %q was accepted", origin)
		}
	}
}

// 只和后台配置的跨域白名单精确比对（规范化默认端口与大小写），没有“与请求同源”这条分支；改了白名单立即生效。
func TestIsConfiguredOriginMatchesOnlyConfiguredOrigins(t *testing.T) {
	useMode(t, gmode.PRODUCT)
	ctx := context.Background()
	useOrigins(t, "https://Console.Example.com:443", "https://portal.example.com")
	for origin, want := range map[string]bool{
		"https://console.example.com":     true,
		"https://portal.example.com":      true,
		"https://console.example.com:444": false,
		"http://console.example.com":      false,
		"https://evil.example":            false,
		"":                                false,
	} {
		if got := IsConfiguredOrigin(ctx, origin); got != want {
			t.Fatalf("IsConfiguredOrigin(%q) = %v, want %v", origin, got, want)
		}
	}
	SetConfiguredOrigins(ctx, []string{"https://portal.example.com"})
	if IsConfiguredOrigin(ctx, "https://console.example.com") || !IsConfiguredOrigin(ctx, "https://portal.example.com") {
		t.Fatal("a replaced allowlist must take effect without a restart")
	}
}

// 开发模式自动允许本机来源（任意端口），本地前端开发服务器不用配置；看起来像本机、实际是外部域名或内网地址的不算。
func TestDevelopmentAllowsLoopbackOriginsWithoutConfiguration(t *testing.T) {
	useMode(t, gmode.DEVELOP)
	useOrigins(t)
	ctx := context.Background()
	for origin, want := range map[string]bool{
		"http://localhost:5666":            true,
		"https://LOCALHOST":                true,
		"http://admin.localhost:5173":      true,
		"http://127.0.0.1:5666":            true,
		"http://127.8.9.10":                true,
		"http://[::1]:5666":                true,
		"http://localhost.evil.example":    false,
		"http://127.0.0.1.evil.example":    false,
		"http://192.168.1.10:5666":         false,
		"https://admin.example.com":        false,
		"http://localhost:5666/admin/page": false,
	} {
		if got := IsConfiguredOrigin(ctx, origin); got != want {
			t.Errorf("IsConfiguredOrigin(%q) = %v, want %v", origin, got, want)
		}
	}
	request := httptest.NewRequest("POST", "http://api.example.com/api/v1/auth/login", nil)
	request.Header.Set("Origin", "http://localhost:5666")
	if !IsTrustedRequest(ctx, request) {
		t.Fatal("a local Vite dev server must be allowed in development mode")
	}
}

// 生产模式下本机来源一律不允许：没配置时不放行，后台名单里有本机地址（例如从开发库恢复的数据）时忽略它们，其余照常生效。
func TestProductionIgnoresLoopbackOrigins(t *testing.T) {
	useMode(t, gmode.PRODUCT)
	useOrigins(t, "https://admin.example.com", "http://localhost:5666", "http://127.0.0.1:5666", "http://[::1]:5666")
	ctx := context.Background()
	if got := ConfiguredOrigins(); len(got) != 1 || got[0] != "https://admin.example.com" {
		t.Fatalf("ConfiguredOrigins() = %v, want only the public origin", got)
	}
	for _, origin := range []string{"http://localhost:5666", "http://127.0.0.1:5666", "http://[::1]:5666", "http://localhost:3000"} {
		if IsConfiguredOrigin(ctx, origin) {
			t.Errorf("production mode must ignore loopback origin %s", origin)
		}
	}
	if !IsConfiguredOrigin(ctx, "https://admin.example.com") {
		t.Fatal("public origins must stay allowed")
	}
	request := httptest.NewRequest("POST", "http://api.example.com/api/v1/auth/login", nil)
	request.Header.Set("Origin", "http://localhost:5666")
	if IsTrustedRequest(ctx, request) {
		t.Fatal("a loopback page must not call the production API cross-origin")
	}
}
