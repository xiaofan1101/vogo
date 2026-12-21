package middleware

import (
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/util/guid"
)

// pathTemplateMatches 判断 r.URL.Path 与路由模板逐段一致：静态段必须相同，{参数} 段可以是任意非空值。
func pathTemplateMatches(template, path string) bool {
	templateSegments := strings.Split(strings.Trim(template, "/"), "/")
	pathSegments := strings.Split(strings.Trim(path, "/"), "/")
	if len(templateSegments) != len(pathSegments) {
		return false
	}
	for i, segment := range templateSegments {
		if strings.HasPrefix(segment, "{") && strings.HasSuffix(segment, "}") {
			if pathSegments[i] == "" {
				return false
			}
			continue
		}
		if segment != pathSegments[i] {
			return false
		}
	}
	return true
}

// GoFrame 选路由前会合并连续斜杠、并在有编码斜杠时按原始路径匹配，而各中间件的前缀检查看的是 r.URL.Path。
// 不规范的路径（连续斜杠、. 或 .. 段、编码的斜杠或反斜杠）在所有路径检查之前直接拒绝，不进入处理器；
// 放行的请求里，路由匹配到的模板和 r.URL.Path 逐段一致，各前缀检查与路由看到的是同一路径。
func TestNonCanonicalPathsAreRejectedBeforeAnyPathCheck(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := g.Server(guid.S())
	server.SetDumpRouterMap(false)
	if err = server.SetListener(listener); err != nil {
		t.Fatal(err)
	}
	var (
		mu       sync.Mutex
		mismatch []string
		handled  int
	)
	probe := func(r *ghttp.Request) {
		if handler := r.GetServeHandler(); handler != nil && handler.Handler.Router != nil {
			route := handler.Handler.Router.Uri
			if !pathTemplateMatches(route, r.URL.Path) || strings.HasPrefix(route, "/api/") != strings.HasPrefix(r.URL.Path, "/api/") {
				mu.Lock()
				mismatch = append(mismatch, fmt.Sprintf("route %s path %s", route, r.URL.Path))
				mu.Unlock()
			}
		}
		r.Middleware.Next()
	}
	server.BindMiddleware("/*", TraceID, RejectNonCanonicalPath, probe)
	for _, route := range []string{"GET:/api/v1/member/oauth/callback/{provider}/{appRef}", "GET:/api/v1/admin/user/list"} {
		server.BindHandler(route, func(r *ghttp.Request) {
			mu.Lock()
			handled++
			mu.Unlock()
			r.Response.Write("handled")
		})
	}
	if err = server.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Shutdown() })
	base := fmt.Sprintf("http://127.0.0.1:%d", server.GetListenedPort())

	for _, test := range []struct {
		path   string
		status int
	}{
		{"//api/v1/member/oauth/callback/github/app", http.StatusBadRequest},
		{"/api/v1//member/oauth/callback/github/app", http.StatusBadRequest},
		{"/api/v1/./member/oauth/callback/github/app", http.StatusBadRequest},
		{"/api/v1/admin/../member/oauth/callback/github/app", http.StatusBadRequest},
		{"/api/v1/member/oauth/callback/%2e%2e/app", http.StatusBadRequest},
		{"/api/v1/member/oauth/callback/github/app/..", http.StatusBadRequest},
		{"/api%2Fv1/member/oauth/callback/github/app", http.StatusBadRequest},
		{"/api/v1/member/oauth/callback/a%2fb/app", http.StatusBadRequest},
		{"/api/v1/member/oauth/callback/a%5Cb/app", http.StatusBadRequest},
		{"/api/v1/member/oauth/callback/github/app", http.StatusOK},
		{"/api/v1/member/oauth/callback/%E4%B8%AD/app", http.StatusOK},
		{"/api/v1/member/oauth/callback/github/app%2Dx", http.StatusOK},
		{"/api/v1/admin/user/list", http.StatusOK},
		// GoFrame 在进入中间件前去掉 r.URL.Path 末尾的斜杠，路由同样忽略末尾斜杠，两边一致。
		{"/api/v1/admin/user/list/", http.StatusOK},
		{"/api/v1/member/oauth/callback/github/app//", http.StatusOK},
	} {
		mu.Lock()
		before := handled
		mu.Unlock()
		response, err := http.Get(base + test.path)
		if err != nil {
			t.Fatal(err)
		}
		_ = response.Body.Close()
		mu.Lock()
		ran := handled - before
		mu.Unlock()
		if response.StatusCode != test.status || (test.status == http.StatusOK) != (ran == 1) {
			t.Errorf("GET %s: status %d want %d, handler ran %d times", test.path, response.StatusCode, test.status, ran)
		}
	}
	if len(mismatch) > 0 {
		t.Fatalf("route matching and r.URL.Path disagree: %v", mismatch)
	}
}
