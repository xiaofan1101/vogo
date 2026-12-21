package auth

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/os/gctx"
	"github.com/gogf/gf/v2/util/guid"

	"vogo/internal/library/token"
	"vogo/internal/middleware"
	"vogo/internal/model"
)

// 退出只按后台 Cookie 撤销会话，撤销失败返回错误，仍清理浏览器中的两个 Cookie。
func TestLogoutRevokesTheSessionOfTheRequestAccessToken(t *testing.T) {
	ctx := gctx.New()
	accessToken, err := token.GenerateAccessTokenWithSessionVersionAndExpireSeconds(ctx, 42, "tenant-a", "alice", "session-a", 1, 0, 60)
	if err != nil {
		t.Fatalf("generate access token: %v", err)
	}
	revocationFailed := errors.New("redis unavailable")
	for _, test := range []struct {
		name        string
		session     string
		revoke      error
		wantSession string
		wantErr     error
	}{
		{name: "revoked", session: accessToken, wantSession: "tenant-a/42/session-a"},
		{name: "revocation failed", session: accessToken, revoke: revocationFailed, wantSession: "tenant-a/42/session-a", wantErr: revocationFailed},
		{name: "no access token", session: "", wantSession: ""},
		{name: "forged access token", session: "forged.token.value", wantSession: ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			var revokedSession string
			var logoutErr error
			response := serveLogout(t, test.session, func(_ context.Context, tenantId string, userId int64, sessionId string, _ int64) error {
				revokedSession = fmt.Sprintf("%s/%d/%s", tenantId, userId, sessionId)
				return test.revoke
			}, &logoutErr)
			if revokedSession != test.wantSession {
				t.Fatalf("revoked session = %q, want %q", revokedSession, test.wantSession)
			}
			if !errors.Is(logoutErr, test.wantErr) {
				t.Fatalf("logout error = %v, want %v", logoutErr, test.wantErr)
			}
			expired := map[string]bool{}
			for _, cookie := range response.Cookies() {
				expired[cookie.Name] = cookie.MaxAge < 0 && cookie.Value == ""
			}
			if !expired["__Host-vogo-admin-session"] || !expired["__Host-vogo-admin-csrf"] {
				t.Fatal("logout must clear both admin cookies")
			}
		})
	}
}

func serveLogout(t *testing.T, session string, revoke logoutSessionRevoker, logoutErr *error) *http.Response {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := g.Server(guid.S())
	server.SetDumpRouterMap(false)
	if err = server.SetListener(listener); err != nil {
		t.Fatal(err)
	}
	server.BindMiddleware("/*", middleware.ResponseHandler)
	server.BindHandler("POST:/logout", func(r *ghttp.Request) {
		*logoutErr = logout(r.Context(), r, revoke)
		r.SetError(*logoutErr)
	})
	if err = server.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Shutdown() })

	request, err := http.NewRequest(http.MethodPost, fmt.Sprintf("http://127.0.0.1:%d/logout", server.GetListenedPort()), nil)
	if err != nil {
		t.Fatal(err)
	}
	request.Host = "admin.example.com"
	request.Header.Set("X-Forwarded-Proto", "https")
	request.AddCookie(&http.Cookie{Name: "__Host-vogo-admin-session", Value: session})
	request.AddCookie(&http.Cookie{Name: "__Host-vogo-member-session", Value: "different"})
	client := http.Client{Timeout: 3 * time.Second}
	response, err := client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	return response
}

// 企业身份登录的浏览器入口（发起授权、回调、目录密码登录）只接受服务端信任的请求来源。
func TestIdentityLoginRequiresTrustedOrigin(t *testing.T) {
	for _, test := range []struct {
		name   string
		origin string
		wantOK bool
	}{
		{name: "same origin", origin: "https://console.example.com", wantOK: true},
		{name: "missing origin", origin: "", wantOK: false},
		{name: "untrusted origin", origin: "https://evil.example", wantOK: false},
	} {
		t.Run(test.name, func(t *testing.T) {
			httpRequest, err := http.NewRequest(http.MethodPost, "https://console.example.com/api/v1/admin/auth/identity/callback", nil)
			if err != nil {
				t.Fatal(err)
			}
			httpRequest.TLS = &tls.ConnectionState{}
			httpRequest.Header.Set("Origin", test.origin)
			request := &ghttp.Request{Request: httpRequest}
			err = validateIdentityRequestOrigin(httpRequest.Context(), request)
			if test.wantOK && err != nil {
				t.Fatalf("trusted origin rejected: %v", err)
			}
			if !test.wantOK && gerror.Code(err).Code() != gcode.CodeSecurityReason.Code() {
				t.Fatalf("untrusted origin error code = %d, want %d", gerror.Code(err).Code(), gcode.CodeSecurityReason.Code())
			}
		})
	}
}

// 使用真实 HTTP 中间件检查发放、回送与撤销，包含 MFA 尚未通过和旧标签页的写请求。
func TestLoginSessionRoundTripOverTLS(t *testing.T) {
	raw, err := token.GenerateAccessTokenWithSessionVersionAndExpireSeconds(gctx.New(), 42, "tenant-a", "alice", "session-a", 1, 0, 60)
	if err != nil {
		t.Fatal(err)
	}
	s := g.Server(guid.S())
	s.SetAddr("127.0.0.1:0")
	s.SetDumpRouterMap(false)
	s.Use(middleware.BusinessContext, middleware.CORS, middleware.ResponseHandler, middleware.AdminBrowser)
	s.BindHandler("POST:/login", func(r *ghttp.Request) {
		output, issueErr := mapLoginOutput(r.GetCtx(), &model.LoginOutput{
			AccessToken: raw, TenantID: "tenant-a", UserID: 42, SessionID: "session-a",
			MfaRequired: r.GetHeader("X-Pending") == "yes", MfaTicket: "opaque-ticket",
		})
		if issueErr != nil {
			r.SetError(issueErr)
			return
		}
		r.Response.WriteJson(output)
	})
	s.BindHandler("POST:/logout", func(r *ghttp.Request) {
		r.SetError(logout(r.GetCtx(), r, func(_ context.Context, tenant string, user int64, session string, _ int64) error {
			if tenant == "tenant-a" && user == 42 && session == "session-a" {
				r.Response.Header().Set("X-Revoked", "yes")
			}
			return nil
		}))
	})
	if err = s.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Shutdown() })
	ts := httptest.NewTLSServer(http.HandlerFunc(s.GetHandler()))
	t.Cleanup(ts.Close)
	call := func(path, proof string, pending bool, cookies []*http.Cookie) *http.Response {
		req, err := http.NewRequest(http.MethodPost, ts.URL+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Origin", ts.URL)
		req.Header.Set("X-CSRF-Token", proof)
		if pending {
			req.Header.Set("X-Pending", "yes")
		}
		for _, cookie := range cookies {
			req.AddCookie(cookie)
		}
		res, err := ts.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		body, err := io.ReadAll(res.Body)
		if err != nil || strings.Contains(string(body), raw) || strings.Contains(string(body), "accessToken") || strings.Contains(string(body), "session-a") {
			t.Fatal("session data leaked into the login response")
		}
		if pending && !strings.Contains(string(body), "opaque-ticket") {
			t.Fatal("MFA ticket missing")
		}
		return res
	}
	pending := call("/login", "anonymous", true, nil)
	if pending.StatusCode != 200 || len(pending.Cookies()) != 0 {
		t.Fatal("MFA challenge established a session")
	}
	login := call("/login", "anonymous", false, nil)
	proof := ""
	for _, c := range login.Cookies() {
		if c.Name == "__Host-vogo-admin-csrf" && !c.HttpOnly {
			proof = c.Value
		}
	}
	if login.StatusCode != 200 || proof == "" {
		t.Fatalf("missing proof, status %d", login.StatusCode)
	}
	denied := call("/logout", "stale", false, login.Cookies())
	if denied.StatusCode != 403 || len(denied.Cookies()) != 0 || denied.Header.Get("X-Revoked") != "" {
		t.Fatalf("stale submission reached logout, status %d", denied.StatusCode)
	}
	revoked := call("/logout", proof, false, login.Cookies())
	if revoked.StatusCode != 200 || revoked.Header.Get("X-Revoked") != "yes" {
		t.Fatalf("logout did not revoke the session, status %d", revoked.StatusCode)
	}
}
