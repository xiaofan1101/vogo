package router

import (
	"fmt"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/util/guid"
)

// 权限、维护、请求体上限等中间件都按 URL 路径判断。GoFrame v2.10.7 之前选路由时优先用客户端的 X-Url-Path
// 请求头，请求一个免检地址、再用这个头就能执行另一个接口；新版在选路由前丢弃这个头。升级框架时这条保证不能回退。
func TestRoutingFollowsTheURLPathNotTheXUrlPathHeader(t *testing.T) {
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
	server.BindHandler("POST:/api/v1/admin/user/change-password", func(r *ghttp.Request) { executed = "change-password" })
	server.BindHandler("POST:/api/v1/admin/user/delete", func(r *ghttp.Request) { executed = "delete" })
	if err = server.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Shutdown() })

	url := fmt.Sprintf("http://127.0.0.1:%d/api/v1/admin/user/change-password", server.GetListenedPort())
	request, _ := http.NewRequest(http.MethodPost, url, strings.NewReader("{}"))
	// 客户端伪造的旧路由头（GoFrame 已废弃的 X-Url-Path）不能把请求转到别的接口。
	request.Header.Set("X-Url-Path", "/api/v1/admin/user/delete")
	response, err := (&http.Client{Timeout: 3 * time.Second}).Do(request)
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()

	if executed != "change-password" {
		t.Fatalf("the request must run the handler of its URL path, ran %q", executed)
	}
}
