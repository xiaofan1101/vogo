package middleware

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/util/guid"

	"vogo/internal/library/requestorigin"
)

// 用真实 GoFrame 路由模板核对第三方回调例外和浏览器边界。回调处理器必须自行校验签名和 state。
func TestBrowserProtocolCallbacksNeverReceiveAmbientCookies(t *testing.T) {
	server := g.Server(guid.S())
	server.SetAddr("127.0.0.1:0")
	server.SetDumpRouterMap(false)
	server.Use(BusinessContext, CORS, ResponseHandler)
	server.Group("/api/v1/member", func(group *ghttp.RouterGroup) {
		group.Middleware(MemberBrowser)
		handler := func(r *ghttp.Request) {
			r.Response.Header().Set("X-Handled", "yes")
			if r.GetHeader("Cookie") != "" {
				r.Response.Header().Set("X-Received-Cookie", "yes")
			}
			r.Response.Write("ok")
		}
		group.POST("/oauth/callback/apple/{appRef}", handler)
		group.POST("/oauth/events/apple/{appRef}/{scope}", handler)
		group.POST("/oauth/events/alipay/{appRef}/{scope}", handler)
		group.POST("/oauth/complete", handler)
	})
	if err := server.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Shutdown() })
	base := fmt.Sprintf("http://127.0.0.1:%d", server.GetListenedPort())
	const sibling = "https://app.example.org"
	previous := requestorigin.ConfiguredOrigins()
	requestorigin.SetConfiguredOrigins(t.Context(), []string{sibling})
	t.Cleanup(func() { requestorigin.SetConfiguredOrigins(t.Context(), previous) })
	client := http.Client{Timeout: 3 * time.Second}
	for _, tc := range []struct {
		method, path, origin, proof string
		status                      int
		handled                     bool
	}{
		{"POST", "callback/apple/app", "https://appleid.apple.com", "", 200, true},
		{"POST", "events/apple/app/provider", "", "", 200, true},
		{"POST", "events/alipay/app/provider", "", "", 200, true},
		{"POST", "complete", "https://appleid.apple.com", "", 403, false},
		{"POST", "complete", base, "", 403, false},
		{"POST", "complete", "", "anonymous", 403, false},
		{"POST", "complete", base, "anonymous", 200, true},
		{"OPTIONS", "complete", base, "", 200, false},
		{"OPTIONS", "complete", sibling, "", 403, false},
		{"POST", "complete", sibling, "anonymous", 403, false},
	} {
		req, err := http.NewRequest(tc.method, base+"/api/v1/member/oauth/"+tc.path, nil)
		if err != nil {
			t.Fatal(err)
		}
		if tc.origin != "" {
			req.Header.Set("Origin", tc.origin)
		}
		if tc.proof != "" {
			req.Header.Set("X-CSRF-Token", tc.proof)
		}
		if tc.method == "OPTIONS" {
			req.Header.Set("Access-Control-Request-Method", "POST")
		}
		req.AddCookie(&http.Cookie{Name: "__Host-vogo-admin-session", Value: "unrelated"})
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		if res.StatusCode != tc.status || (res.Header.Get("X-Handled") != "") != tc.handled {
			t.Errorf("%s %s: got %d handled=%s", tc.method, tc.path, res.StatusCode, res.Header.Get("X-Handled"))
		}
		if tc.path != "complete" && (res.Header.Get("X-Received-Cookie") != "" || res.Header.Get("Access-Control-Allow-Credentials") != "") {
			t.Errorf("%s: callback exposed browser credentials", tc.path)
		}
		if tc.origin == sibling && res.Header.Get("Access-Control-Allow-Origin") != "" {
			t.Errorf("%s: another allowed site was granted credentialed CORS", tc.method)
		}
	}
}
