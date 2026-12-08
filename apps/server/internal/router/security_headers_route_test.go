package router

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"vogo/internal/middleware"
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

// HSTS 只在可信代理报告 X-Forwarded-Proto: https 时发送；不可信来源伪造的协议头不算。
func TestHSTSOnlyForHTTPSThroughTrustedProxy(t *testing.T) {
	baseURL := startFrontendTestServer(t, "<!doctype html><title>Portal</title>", false)
	t.Cleanup(func() {
		t.Setenv("VOGO_TRUSTED_PROXY_CIDRS", "")
		_ = middleware.ConfigureClientIP(context.Background())
	})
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
	t.Setenv("VOGO_TRUSTED_PROXY_CIDRS", "")
	if err := middleware.ConfigureClientIP(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := hsts("https"); got != "" {
		t.Fatalf("X-Forwarded-Proto from an untrusted peer must be ignored, HSTS = %q", got)
	}
	t.Setenv("VOGO_TRUSTED_PROXY_CIDRS", "127.0.0.1/32")
	if err := middleware.ConfigureClientIP(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := hsts("https"); got != "max-age=31536000" {
		t.Fatalf("HTTPS through the trusted proxy must send HSTS without includeSubDomains, got %q", got)
	}
	if got := hsts("http"); got != "" {
		t.Fatalf("plain HTTP through the trusted proxy must not send HSTS, got %q", got)
	}
}
