package common

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/os/gctx"
	"github.com/gogf/gf/v2/util/guid"

	"vogo/internal/middleware"
	"vogo/utility"
)

func TestLogoutCanInvalidateSessionFromRefreshCookie(t *testing.T) {
	source, err := os.ReadFile("auth.go")
	if err != nil {
		t.Fatalf("read auth.go: %v", err)
	}
	content := string(source)
	if !strings.Contains(content, "ParseRefreshToken") || !strings.Contains(content, "logoutSessionIdentity") {
		t.Fatal("logout must fall back to the refresh cookie when the access token is missing")
	}
}

func TestLogoutSessionIdentityFallsBackToValidRefreshToken(t *testing.T) {
	ctx := gctx.New()
	token, err := utility.GenerateRefreshTokenWithSessionVersionAndExpireSeconds(ctx, 42, "tenant-a", "session-a", 1, 60)
	if err != nil {
		t.Fatalf("generate refresh token: %v", err)
	}
	identity, ok := logoutSessionIdentity(ctx, "", token)
	if !ok || identity.TenantID != "tenant-a" || identity.UserID != 42 ||
		identity.SessionID != "session-a" || identity.SessionVersion != 1 {
		t.Fatalf("logout identity = (%+v, %t)", identity, ok)
	}
}

func TestRefreshTokenCookieUsesBrowserCSRFDefenses(t *testing.T) {
	cookie := newRefreshTokenCookie("token", 60)
	if !cookie.HttpOnly || !cookie.Secure || cookie.SameSite != http.SameSiteLaxMode {
		t.Fatalf("refresh cookie is not hardened: %+v", cookie)
	}
}

// 服务端撤销会话失败时，前端照样会清掉本机登录；退出接口要返回错误而不是假装成功，
// 同时让浏览器删掉刷新 Cookie，不能让这台电脑上的人再用它刷新出新的访问令牌。
func TestLogoutClearsRefreshCookieEvenWhenSessionRevocationFails(t *testing.T) {
	ctx := gctx.New()
	refreshToken, err := utility.GenerateRefreshTokenWithSessionVersionAndExpireSeconds(ctx, 42, "tenant-a", "session-a", 1, 60)
	if err != nil {
		t.Fatalf("generate refresh token: %v", err)
	}
	revocationFailed := errors.New("redis unavailable")
	for _, test := range []struct {
		name    string
		revoke  error
		wantErr error
	}{
		{name: "revoked", revoke: nil, wantErr: nil},
		{name: "revocation failed", revoke: revocationFailed, wantErr: revocationFailed},
	} {
		t.Run(test.name, func(t *testing.T) {
			var revokedSession string
			var logoutErr error
			response := serveLogout(t, refreshToken, func(_ context.Context, tenantId string, userId int64, sessionId string, _ int64) error {
				revokedSession = fmt.Sprintf("%s/%d/%s", tenantId, userId, sessionId)
				return test.revoke
			}, &logoutErr)
			if revokedSession != "tenant-a/42/session-a" {
				t.Fatalf("revoked session = %q, want the refresh cookie's session", revokedSession)
			}
			if !errors.Is(logoutErr, test.wantErr) {
				t.Fatalf("logout error = %v, want %v", logoutErr, test.wantErr)
			}
			if !refreshCookieCleared(response) {
				t.Fatalf("refresh cookie was not cleared, Set-Cookie=%q", response.Header.Values("Set-Cookie"))
			}
		})
	}
}

func serveLogout(t *testing.T, refreshToken string, revoke logoutSessionRevoker, logoutErr *error) *http.Response {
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
	request.AddCookie(&http.Cookie{Name: refreshTokenCookieName, Value: refreshToken})
	client := http.Client{Timeout: 3 * time.Second}
	response, err := client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	return response
}

func refreshCookieCleared(response *http.Response) bool {
	for _, cookie := range response.Cookies() {
		if cookie.Name == refreshTokenCookieName && cookie.Value == "" && cookie.MaxAge < 0 {
			return true
		}
	}
	return false
}

func TestRefreshTokenRequiresTrustedOrigin(t *testing.T) {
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
			httpRequest, err := http.NewRequest(http.MethodPost, "https://console.example.com/api/v1/admin/auth/refresh", nil)
			if err != nil {
				t.Fatal(err)
			}
			httpRequest.TLS = &tls.ConnectionState{}
			httpRequest.Header.Set("Origin", test.origin)
			request := &ghttp.Request{Request: httpRequest}
			err = validateRefreshRequestOrigin(httpRequest.Context(), request)
			if test.wantOK && err != nil {
				t.Fatalf("trusted origin rejected: %v", err)
			}
			if !test.wantOK && gerror.Code(err).Code() != gcode.CodeSecurityReason.Code() {
				t.Fatalf("untrusted origin error code = %d, want %d", gerror.Code(err).Code(), gcode.CodeSecurityReason.Code())
			}
		})
	}
}
