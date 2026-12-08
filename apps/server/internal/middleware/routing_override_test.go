package middleware

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/util/guid"
)

// GoFrame 选路由时优先使用 X-Url-Path 请求头，而权限等中间件按 URL 路径判断：请求一个免检地址、
// 再用这个头让框架执行另一个接口，就能绕过权限。带这个头的请求必须在执行接口前被拒绝。
func TestRoutingOverrideHeaderIsRejected(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := g.Server(guid.S())
	server.SetDumpRouterMap(false)
	if err = server.SetListener(listener); err != nil {
		t.Fatal(err)
	}
	executed := ""
	server.BindMiddleware("/*", ResponseHandler, RejectRoutingOverride)
	server.BindHandler("POST:/api/v1/admin/user/change-password", func(r *ghttp.Request) { executed = "change-password" })
	server.BindHandler("POST:/api/v1/admin/user/delete", func(r *ghttp.Request) { executed = "delete" })
	if err = server.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Shutdown() })

	request, _ := http.NewRequest(http.MethodPost, fmt.Sprintf("http://127.0.0.1:%d/api/v1/admin/user/change-password", server.GetListenedPort()), strings.NewReader("{}"))
	request.Header.Set("X-Url-Path", "/api/v1/admin/user/delete")
	response, err := (&http.Client{Timeout: 3 * time.Second}).Do(request)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(response.Body)
	_ = response.Body.Close()
	if executed != "" {
		t.Fatalf("a request overriding the route must not run any handler, ran %s", executed)
	}
	if !strings.Contains(string(body), "X-Url-Path") {
		t.Fatalf("the rejection must explain the header, got %s", body)
	}
}

// 拦截必须作为全局中间件注册在请求体上限和所有路由分组之前。
func TestRoutingOverrideIsRejectedForEveryRoute(t *testing.T) {
	source, err := os.ReadFile("../router/routes.go")
	if err != nil {
		t.Fatal(err)
	}
	content := string(source)
	reject, limit := strings.Index(content, "s.Use(middleware.RejectRoutingOverride)"), strings.Index(content, "s.Use(middleware.RequestBodyLimit(")
	if reject < 0 || limit < 0 || reject > limit {
		t.Fatal("RejectRoutingOverride must be a global middleware registered before the request body limit")
	}
}
