package common

import (
	"crypto/tls"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/os/gctx"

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

func TestLogoutDoesNotReportSuccessWhenServerSessionRemovalFails(t *testing.T) {
	source, err := os.ReadFile("auth.go")
	if err != nil {
		t.Fatalf("read auth.go: %v", err)
	}
	content := string(source)
	if strings.Contains(content, "移除在线会话失败 error=%s") {
		t.Fatal("logout must return session removal errors instead of logging and reporting success")
	}
	logoutStart := strings.Index(content, "func (c *cAuth) Logout")
	if logoutStart < 0 {
		t.Fatal("Logout method not found")
	}
	logoutSource := content[logoutStart:]
	removeIndex := strings.Index(logoutSource, "service.Online().LogoutSession")
	clearCookieIndex := strings.Index(logoutSource, `newRefreshTokenCookie("", -1)`)
	if removeIndex < 0 || clearCookieIndex < 0 || clearCookieIndex < removeIndex {
		t.Fatal("a valid logout identity must keep its refresh cookie until server-side session revocation succeeds")
	}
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
