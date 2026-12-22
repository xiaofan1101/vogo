package router

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"vogo/internal/middleware"
	systemconfig "vogo/internal/service/system/config"
)

// 所有响应（接口、静态资源、入口页、404）都带通用安全头；只有后台和门户的入口页带 CSP，
// 静态文件服务直接返回的入口页（/admin/、/admin/index.html）与前端路由回退的入口页一样带上。
func TestSecurityHeadersOnEveryResponseAndCSPOnlyOnEntryPages(t *testing.T) {
	const portalHTML = "<!doctype html><title>Portal</title><script>console.log(1)</script>"
	portalHash := "'sha256-CihokcEcBW4atb/CW/XWsvWwbTjqwQlE9nj9ii5ww5M='"
	portalPolicy := strings.Replace(middleware.DefaultContentSecurityPolicy, "script-src 'self'", "script-src 'self' "+portalHash, 1)
	for _, embedded := range []bool{false, true} {
		t.Run(fmt.Sprintf("embedded=%t", embedded), func(t *testing.T) {
			baseURL := startFrontendTestServer(t, portalHTML, embedded)
			for path, wantPolicy := range map[string]string{
				"/":                     portalPolicy,
				"/news/1":               portalPolicy,
				"/admin/":               middleware.DefaultContentSecurityPolicy,
				"/admin/index.html":     middleware.DefaultContentSecurityPolicy,
				"/admin/system/user":    middleware.DefaultContentSecurityPolicy,
				"/assets/app-1a2b3c.js": "",
				"/assets/missing.js":    "",
				"/api/v1/missing":       "",
			} {
				response, _ := requestFrontend(t, http.MethodGet, baseURL+path)
				assertCommonSecurityHeaders(t, path, response)
				if got := response.Header.Get("Content-Security-Policy"); got != wantPolicy {
					t.Fatalf("%s: Content-Security-Policy = %q, want %q", path, got, wantPolicy)
				}
				if got := response.Header.Get("Strict-Transport-Security"); got != "" {
					t.Fatalf("%s: plain HTTP without a trusted proxy must not send HSTS, got %q", path, got)
				}
			}
		})
	}
}

func assertCommonSecurityHeaders(t *testing.T, path string, response *http.Response) {
	t.Helper()
	for name, want := range map[string]string{
		"X-Content-Type-Options": "nosniff",
		"X-Frame-Options":        "SAMEORIGIN",
		"Referrer-Policy":        "strict-origin-when-cross-origin",
	} {
		if got := response.Header.Get(name); got != want {
			t.Fatalf("%s: %s = %q, want %q", path, name, got, want)
		}
	}
	policy := response.Header.Get("Permissions-Policy")
	for _, feature := range []string{"camera=()", "microphone=()", "geolocation=()"} {
		if !strings.Contains(policy, feature) {
			t.Fatalf("%s: Permissions-Policy %q must disable %s", path, policy, feature)
		}
	}
}

// trustProxies 登记可信代理（只登记一次），再把后台配置的可信代理换成 cidrs，测试结束恢复。
func trustProxies(t *testing.T, cidrs ...string) {
	t.Helper()
	ctx := context.Background()
	middleware.ConfigureClientIP(ctx)
	t.Cleanup(systemconfig.SetPlatformRuntimeValuesForTest(ctx, map[string]string{systemconfig.TrustedProxyCIDRsKey: strings.Join(cidrs, "\n")}))
}

// HSTS 只在可信代理报告 X-Forwarded-Proto: https 时发送；不可信来源伪造的协议头不算。
func TestHSTSOnlyForHTTPSThroughTrustedProxy(t *testing.T) {
	baseURL := startFrontendTestServer(t, "<!doctype html><title>Portal</title>", false)
	hsts := func(proto string) string {
		request, err := http.NewRequest(http.MethodGet, baseURL+"/api/v1/missing", nil)
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("X-Forwarded-Proto", proto)
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		_ = response.Body.Close()
		return response.Header.Get("Strict-Transport-Security")
	}
	trustProxies(t)
	if got := hsts("https"); got != "" {
		t.Fatalf("X-Forwarded-Proto from an untrusted peer must be ignored, HSTS = %q", got)
	}
	trustProxies(t, "127.0.0.1/32")
	if got := hsts("https"); got != "max-age=31536000" {
		t.Fatalf("HTTPS through the trusted proxy must send HSTS without includeSubDomains, got %q", got)
	}
	if got := hsts("http"); got != "" {
		t.Fatalf("plain HTTP through the trusted proxy must not send HSTS, got %q", got)
	}
}

// 平台在后台改了入口页 CSP 或可信代理，正在运行的服务不用重启，下一个请求就按新值返回响应头。
func TestSecurityHeadersFollowBackendConfigWithoutRestart(t *testing.T) {
	baseURL := startFrontendTestServer(t, "<!doctype html><title>Portal</title>", false)
	ctx := context.Background()
	middleware.ConfigureClientIP(ctx)
	middleware.ConfigureSecurityHeaders(ctx)
	headers := func() http.Header {
		request, err := http.NewRequest(http.MethodGet, baseURL+"/admin/", nil)
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("X-Forwarded-Proto", "https")
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		_ = response.Body.Close()
		return response.Header
	}
	t.Cleanup(systemconfig.SetPlatformRuntimeValuesForTest(ctx, nil))
	before := headers()
	if got := before.Get("Content-Security-Policy"); got != middleware.DefaultContentSecurityPolicy {
		t.Fatalf("an unset policy must use the default, got %q", got)
	}
	if got := before.Get("Strict-Transport-Security"); got != "" {
		t.Fatalf("without trusted proxies the forwarded proto must be ignored, HSTS = %q", got)
	}

	custom := "default-src 'self'; script-src 'self' https://cdn.example.com"
	t.Cleanup(systemconfig.SetPlatformRuntimeValuesForTest(ctx, map[string]string{
		systemconfig.ContentSecurityPolicyKey: custom,
		systemconfig.TrustedProxyCIDRsKey:     "127.0.0.1/32",
	}))
	after := headers()
	if got := after.Get("Content-Security-Policy"); got != custom {
		t.Fatalf("the entry page must use the policy saved in the backend, got %q", got)
	}
	if got := after.Get("Strict-Transport-Security"); got != "max-age=31536000" {
		t.Fatalf("the trusted proxy saved in the backend must take effect, HSTS = %q", got)
	}
}
