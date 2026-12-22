package admin

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/util/guid"

	"vogo/internal/library/ratelimit"
	"vogo/internal/middleware"
)

// 逐条检查实际路由中间件，特别是同一前缀下的公开、租户与平台接口。
func TestBoundAdminMiddleware(t *testing.T) {
	server := g.Server(guid.S())
	server.SetAddr("127.0.0.1:0")
	server.SetDumpRouterMap(false)
	server.Group("/api/v1", Bind)
	if err := server.Start(); err != nil {
		t.Fatal(err)
	}
	defer server.Shutdown()
	required := []ghttp.HandlerFunc{middleware.AdminBrowser, middleware.AdminAuth, middleware.AdminRateLimit, middleware.OperLog, middleware.TenantResolver, middleware.AccountGuard, middleware.Permission, middleware.FieldPermission}
	seen := map[string]bool{}
	for _, route := range server.GetRoutes() {
		if !route.Handler.Info.IsStrictRoute {
			continue
		}
		path := route.Route
		seen[route.Method+" "+path] = true
		handlers := route.Handler.Middleware
		index := func(fn ghttp.HandlerFunc) int {
			return slices.IndexFunc(handlers, func(h ghttp.HandlerFunc) bool { return reflect.ValueOf(fn).Pointer() == reflect.ValueOf(h).Pointer() })
		}
		class, _ := ratelimit.Listed(route.Method, path)
		if class == ratelimit.ClassAdminAuth {
			if index(middleware.AdminBrowser) < 0 || index(middleware.AdminAuth) >= 0 || index(middleware.RejectAmbiguousParams) < 0 {
				t.Errorf("unexpected login guards for %s", path)
			}
			continue
		}
		last := -1
		for _, mw := range required {
			i := index(mw)
			if i <= last {
				t.Errorf("%s middleware missing or out of order at %d", path, last+1)
				break
			}
			last = i
		}
		platform := index(middleware.PlatformOnly) >= 0
		if strings.HasPrefix(path, "/api/v1/admin/platform/") || strings.HasPrefix(path, "/api/v1/admin/cron/") || strings.HasPrefix(path, "/api/v1/admin/menu/") || strings.HasPrefix(path, "/api/v1/admin/storage-config/") {
			if platform == (path == "/api/v1/admin/menu/all") {
				t.Errorf("wrong platform boundary on %s", path)
			}
		}
	}
	for _, key := range ratelimit.ListedRoutes() {
		method, path, _ := strings.Cut(key, " ")
		if class, _ := ratelimit.Listed(method, path); class == ratelimit.ClassAdminAuth && !seen[key] {
			t.Errorf("missing auth route %s", key)
		}
	}
	for _, key := range []string{"POST /api/v1/admin/auth/logout", "GET /api/v1/admin/menu/all", "GET /api/v1/admin/menu/list", "GET /api/v1/admin/cron/list"} {
		if !seen[key] {
			t.Errorf("missing route %s", key)
		}
	}
}
