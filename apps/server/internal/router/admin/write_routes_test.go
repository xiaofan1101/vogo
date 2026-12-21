package admin

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/util/guid"

	"vogo/internal/middleware"
)

// 使用正式绑定的请求类型，截在鉴权之前，避免把未登录误判成拒绝了非法主键。
func TestWriteRouteIDs(t *testing.T) {
	server := g.Server(guid.S())
	server.SetAddr("127.0.0.1:0")
	server.SetDumpRouterMap(false)
	server.SetErrorLogEnabled(false)
	server.Group("/api/v1", func(group *ghttp.RouterGroup) {
		group.Middleware(func(r *ghttp.Request) {
			r.Middleware.Next()
			if err := r.GetError(); err != nil {
				r.Response.Write(err.Error())
			}
		}, middleware.RejectAmbiguousParams, func(r *ghttp.Request) { r.Response.Write("accepted") })
		Bind(group)
	})
	if err := server.Start(); err != nil {
		t.Fatal(err)
	}
	defer server.Shutdown()
	routes := map[string]reflect.Type{}
	for _, route := range server.GetRoutes() {
		if route.Method == "POST" && route.Handler.Info.IsStrictRoute {
			routes[route.Route] = route.Handler.Info.Value.Type().In(1).Elem()
		}
	}
	pairs := 0
	for path, create := range routes {
		if !strings.HasSuffix(path, "/create") || create.Field(0).Tag.Get("rejectId") != "true" {
			continue
		}
		update, ok := routes[strings.TrimSuffix(path, "/create")+"/update"]
		if !ok {
			continue
		}
		pairs++
		t.Run(path, func(t *testing.T) {
			for _, field := range reflect.VisibleFields(create) {
				if strings.EqualFold(field.Name, "id") {
					t.Fatal("create exposes an id field")
				}
			}
			err := g.Validator().Data(reflect.New(update).Interface()).Run(context.Background())
			rejected := false
			if err != nil {
				for name := range err.Maps() {
					if strings.EqualFold(name, "id") {
						rejected = true
					}
				}
			}
			if !rejected {
				t.Errorf("update did not reject missing id: %v", err)
			}
			for _, body := range []string{`{"id":0}`, `{"id":null}`, `{"ID":"1"}`, `{"i_d":""}`, `{"nested":{"id":1}}`} {
				response, err := http.Post(fmt.Sprintf("http://127.0.0.1:%d%s", server.GetListenedPort(), path), "application/json", strings.NewReader(body))
				if err != nil {
					t.Fatal(err)
				}
				raw, err := io.ReadAll(response.Body)
				response.Body.Close()
				if err != nil {
					t.Fatal(err)
				}
				if (string(raw) == "accepted") != strings.Contains(body, "nested") {
					t.Fatalf("unexpected response for %s: %s", body, raw)
				}
			}
		})
	}
	if pairs < 38 {
		t.Fatalf("expected at least 38 split routes, checked %d", pairs)
	}
}
