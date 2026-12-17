package common

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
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
)

// 退出只按请求里的访问令牌撤销会话：没有刷新令牌，也不再从 Cookie 里找会话；撤销失败返回错误，不假装成功。
func TestLogoutRevokesTheSessionOfTheRequestAccessToken(t *testing.T) {
	ctx := gctx.New()
	accessToken, err := token.GenerateAccessTokenWithSessionVersionAndExpireSeconds(ctx, 42, "tenant-a", "alice", nil, "session-a", 1, 0, 60)
	if err != nil {
		t.Fatalf("generate access token: %v", err)
	}
	revocationFailed := errors.New("redis unavailable")
	for _, test := range []struct {
		name          string
		authorization string
		revoke        error
		wantSession   string
		wantErr       error
	}{
		{name: "revoked", authorization: "Bearer " + accessToken, wantSession: "tenant-a/42/session-a"},
		{name: "revocation failed", authorization: "Bearer " + accessToken, revoke: revocationFailed, wantSession: "tenant-a/42/session-a", wantErr: revocationFailed},
		{name: "no access token", authorization: "", wantSession: ""},
		{name: "forged access token", authorization: "Bearer forged.token.value", wantSession: ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			var revokedSession string
			var logoutErr error
			response := serveLogout(t, test.authorization, func(_ context.Context, tenantId string, userId int64, sessionId string, _ int64) error {
				revokedSession = fmt.Sprintf("%s/%d/%s", tenantId, userId, sessionId)
				return test.revoke
			}, &logoutErr)
			if revokedSession != test.wantSession {
				t.Fatalf("revoked session = %q, want %q", revokedSession, test.wantSession)
			}
			if !errors.Is(logoutErr, test.wantErr) {
				t.Fatalf("logout error = %v, want %v", logoutErr, test.wantErr)
			}
			if len(response.Header.Values("Set-Cookie")) != 0 {
				t.Fatalf("logout must not set cookies, Set-Cookie=%q", response.Header.Values("Set-Cookie"))
			}
		})
	}
}

func serveLogout(t *testing.T, authorization string, revoke logoutSessionRevoker, logoutErr *error) *http.Response {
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
	if authorization != "" {
		request.Header.Set("Authorization", authorization)
	}
	// 旧的刷新 Cookie 不再被读取，带上也不能撤销会话。
	request.AddCookie(&http.Cookie{Name: "jwt", Value: "stale"})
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
