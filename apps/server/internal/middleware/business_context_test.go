package middleware

import (
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/internal/consts"
	"vogo/internal/library/bizctx"
)

func TestBusinessContextValuesCaptureRequestMetadata(t *testing.T) {
	request := &ghttp.Request{Request: httptest.NewRequest("GET", "http://tenant.example.com/health", nil)}
	request.SetCtxVar(consts.CtxKeyTraceId, "trace-a")
	request.Host = "tenant.example.com"
	values := businessContextValues(request)
	if values.TraceID != "trace-a" || values.Host != "tenant.example.com" {
		t.Fatalf("request metadata was not captured: %#v", values)
	}
}

func TestSyncBusinessContextPreservesRequestMetadata(t *testing.T) {
	request := &ghttp.Request{Request: httptest.NewRequest("GET", "http://tenant.example.com/health", nil)}
	request.SetCtx(bizctx.WithValues(request.GetCtx(), bizctx.Values{TraceID: "trace-a", Host: "tenant.example.com"}))
	syncBusinessContext(request, bizctx.Values{TenantID: "tenant-a", UserID: 42, Username: "alice"})
	values := bizctx.Current(request.GetCtx())
	if values.TraceID != "trace-a" || values.Host != "tenant.example.com" || values.TenantID != "tenant-a" || values.UserID != 42 {
		t.Fatalf("identity synchronization lost request metadata: %#v", values)
	}
}

func TestBusinessContextMiddlewareIsRegisteredAndIdentityIsSynchronized(t *testing.T) {
	cmdSource, err := os.ReadFile("../router/routes.go")
	if err != nil {
		t.Fatal(err)
	}
	authSource, err := os.ReadFile("auth.go")
	if err != nil {
		t.Fatal(err)
	}
	tenantSource, err := os.ReadFile("tenant.go")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(cmdSource), "s.Use(middleware.TraceID)\n\ts.Use(middleware.BusinessContext)") {
		t.Fatal("BusinessContext middleware must be registered immediately after TraceID")
	}
	if !strings.Contains(string(authSource), "syncBusinessContext(r, bizctx.Values{") {
		t.Fatal("AdminAuth must synchronize authenticated identity")
	}
	if !strings.Contains(string(tenantSource), "syncBusinessContext(r, bizctx.Values{TenantID: tenantId})") {
		t.Fatal("TenantResolver must synchronize resolved tenant identity")
	}
}

func TestAdminSessionVersionFlowsFromJWTIntoAccountGuard(t *testing.T) {
	authSource, err := os.ReadFile("auth.go")
	if err != nil {
		t.Fatal(err)
	}
	guardSource, err := os.ReadFile("permission.go")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(authSource), "CtxKeySessionVersion, claims.SessionVersion") {
		t.Fatal("AdminAuth must preserve the JWT session version for the account guard")
	}
	for _, fragment := range []string{"auth_session_version", "SessionVersionsMatch", "CtxKeySessionVersion"} {
		if !strings.Contains(string(guardSource), fragment) {
			t.Fatalf("AccountGuard missing database session version check %q", fragment)
		}
	}
}

func TestBusinessContextIgnoresUntrustedForwardingHeaders(t *testing.T) {
	request := &ghttp.Request{Request: httptest.NewRequest("GET", "http://tenant.example.com/health", nil)}
	request.RemoteAddr = "192.0.2.10:45000"
	request.Header.Set("X-Forwarded-For", "198.51.100.7")
	request.Header.Set("X-Real-IP", "198.51.100.8")
	if got := businessContextValues(request).ClientIP; got != "192.0.2.10" {
		t.Fatalf("untrusted forwarding header changed client IP: %s", got)
	}
}

// 修复前 User-Agent 只去掉首尾空白：超过 512 个字符时，下载请求的操作审计插入失败（sys_log.user_agent 是 varchar(512)），
// 文件照常下载走而审计里没有记录；会员登录日志的 text 列则整段写入。现在进入业务上下文时统一按字符截断。
func TestBusinessContextTruncatesTheUserAgent(t *testing.T) {
	request := &ghttp.Request{Request: httptest.NewRequest("GET", "http://tenant.example.com/health", nil)}
	request.Header.Set("User-Agent", "  "+strings.Repeat("浏", maxUserAgentChars)+"overflow  ")
	values := businessContextValues(request)
	if got := []rune(values.UserAgent); len(got) != maxUserAgentChars || string(got) != strings.Repeat("浏", maxUserAgentChars) {
		t.Fatalf("user agent kept %d characters, want the first %d", len(got), maxUserAgentChars)
	}
	request.Header.Set("User-Agent", " Mozilla/5.0 ")
	if values := businessContextValues(request); values.UserAgent != "Mozilla/5.0" {
		t.Fatalf("a short user agent must be kept as is, got %q", values.UserAgent)
	}
}
