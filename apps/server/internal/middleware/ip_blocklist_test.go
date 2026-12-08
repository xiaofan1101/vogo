package middleware

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/util/guid"

	"vogo/internal/library/bizctx"
	"vogo/internal/library/clientip"
	"vogo/internal/library/ipallowlist"
)

// serveIPBlocklist 启动一个只挂黑名单中间件的服务；客户端 IP 由测试通过请求头指定（生产环境由 BusinessContext 按可信代理识别）。
func serveIPBlocklist(t *testing.T, list *atomic.Pointer[ipallowlist.List]) string {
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
	withClientIP := func(r *ghttp.Request) {
		r.SetCtx(bizctx.WithValues(r.GetCtx(), bizctx.Values{ClientIP: r.Header.Get("X-Test-Client-IP")}))
		r.Middleware.Next()
	}
	server.BindMiddleware("/*", withClientIP, ResponseHandler, IPBlocklist(func(context.Context) ipallowlist.List { return *list.Load() }))
	server.BindHandler("GET:/api/v1/admin/user/list", func(r *ghttp.Request) { r.Response.Write("reached") })
	server.BindHandler("GET:/api/v1/member/profile", func(r *ghttp.Request) { r.Response.Write("reached") })
	if err = server.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Shutdown() })
	return fmt.Sprintf("http://127.0.0.1:%d", server.GetListenedPort())
}

func getAs(t *testing.T, url, clientIP string) (int, string) {
	t.Helper()
	request, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("X-Test-Client-IP", clientIP)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, _ := io.ReadAll(response.Body)
	return response.StatusCode, string(body)
}

// 名单里的 IP 和网段访问任何接口（后台、会员）都返回 403 和原因；其他地址照常访问；名单改动后下一个请求就按新名单判断。
func TestIPBlocklistRejectsListedAddressesOnEveryRoute(t *testing.T) {
	var list atomic.Pointer[ipallowlist.List]
	blocked, err := ipallowlist.Parse("203.0.113.0/24 # 扫描器\n2001:db8::1")
	if err != nil {
		t.Fatal(err)
	}
	list.Store(&blocked)
	baseURL := serveIPBlocklist(t, &list)
	for _, test := range []struct {
		path, ip string
		blocked  bool
	}{
		{"/api/v1/admin/user/list", "203.0.113.7", true},
		{"/api/v1/member/profile", "203.0.113.200", true},
		{"/api/v1/admin/user/list", "2001:db8::1", true},
		{"/api/v1/admin/user/list", "198.51.100.1", false},
		{"/api/v1/member/profile", "", false},
	} {
		status, body := getAs(t, baseURL+test.path, test.ip)
		if test.blocked && (status != http.StatusForbidden || !strings.Contains(body, "你的 IP 已被禁止访问") || strings.Contains(body, "reached")) {
			t.Fatalf("%s from %s must be rejected, status=%d body=%s", test.path, test.ip, status, body)
		}
		if !test.blocked && (status != http.StatusOK || body != "reached") {
			t.Fatalf("%s from %s must pass, status=%d body=%s", test.path, test.ip, status, body)
		}
	}
	empty := ipallowlist.List{}
	list.Store(&empty)
	if status, body := getAs(t, baseURL+"/api/v1/admin/user/list", "203.0.113.7"); status != http.StatusOK || body != "reached" {
		t.Fatalf("an emptied list must let the address through, status=%d body=%s", status, body)
	}
}

// 页面和静态文件由 GoFrame 直接返回、不经过中间件，在服务器最外层按同一份名单拦下：名单里的地址看到 403 和一行文字
// （按浏览器语言）；/api 下的请求交给中间件按统一格式返回；名单外的地址照常访问。转发头只认可信代理写的，直连伪造的不算。
func TestBlockListedPagesStopsPagesAndStaticFiles(t *testing.T) {
	resolver, err := clientip.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	previous := clientIPResolver.Load()
	clientIPResolver.Store(resolver)
	t.Cleanup(func() { clientIPResolver.Store(previous) })
	blocked, err := ipallowlist.Parse("203.0.113.0/24")
	if err != nil {
		t.Fatal(err)
	}
	reached := 0
	handler := BlockListedPages(func(w http.ResponseWriter, _ *http.Request) {
		reached++
		_, _ = io.WriteString(w, "page")
	}, func(context.Context) ipallowlist.List { return blocked })
	request := func(path, remote, language, forwarded string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, path, nil)
		r.RemoteAddr = remote
		r.Header.Set("Accept-Language", language)
		if forwarded != "" {
			r.Header.Set("X-Forwarded-For", forwarded)
		}
		w := httptest.NewRecorder()
		handler(w, r)
		return w
	}
	for _, path := range []string{"/", "/index.html", "/admin/", "/assets/app.js"} {
		w := request(path, "203.0.113.9:5000", "zh-CN", "")
		if w.Code != http.StatusForbidden || w.Body.String() != "你的 IP 已被禁止访问" || !strings.HasPrefix(w.Header().Get("Content-Type"), "text/plain") {
			t.Fatalf("%s from a listed address = %d %q", path, w.Code, w.Body.String())
		}
	}
	if w := request("/", "203.0.113.9:5000", "en-US", ""); w.Body.String() != "Access from your IP address is blocked." {
		t.Fatalf("the message must follow the browser language, got %q", w.Body.String())
	}
	if reached != 0 {
		t.Fatalf("listed addresses must not reach the server, reached=%d", reached)
	}
	for _, test := range []struct{ path, remote, forwarded string }{
		{"/api/v1/health", "203.0.113.9:5000", ""}, // 接口交给中间件，返回统一格式
		{"/", "198.51.100.7:5000", ""},             // 名单外
		{"/", "198.51.100.7:5000", "203.0.113.9"},  // 直连伪造的转发头不算
	} {
		if w := request(test.path, test.remote, "zh-CN", test.forwarded); w.Code != http.StatusOK || w.Body.String() != "page" {
			t.Fatalf("%s from %s must reach the server, got %d %q", test.path, test.remote, w.Code, w.Body.String())
		}
	}
}
