package admin

import (
	"regexp"
	"strings"
	"testing"

	"vogo/internal/library/ratelimit"
)

// 后台限流紧跟后台认证，先于操作日志、租户解析和权限查询。
func TestAdminMiddlewareOrder(t *testing.T) {
	raw, err := readAdminSource()
	if err != nil {
		t.Fatal(err)
	}
	source := string(raw)
	previous := -1
	for _, fragment := range []string{
		"group.Middleware(middleware.AdminAuth)",
		"group.Middleware(middleware.AdminRateLimit)",
		"group.Middleware(middleware.OperLog)",
		"group.Middleware(middleware.TenantResolver)",
		"group.Middleware(middleware.Permission)",
	} {
		index := strings.Index(source, fragment)
		if index < 0 || index <= previous || strings.Count(source, fragment) != 1 {
			t.Fatalf("%s must be registered exactly once, in order after AdminAuth", fragment)
		}
		previous = index
	}
}

// 后台未登录的路由不经过 AdminRateLimit，只能由全局限流按 admin.auth 类别计数：新增这类路由时必须同步登记到类别表，
// 否则它会被当作需要登录的后台路由，两个限流中间件都不计数。
func TestUnauthenticatedAdminRoutesAreCountedByTheGlobalLimiter(t *testing.T) {
	raw, err := readAdminSource()
	if err != nil {
		t.Fatal(err)
	}
	source := string(raw)
	start := strings.Index(source, `group.Group("/admin"`)
	end := strings.Index(source, "group.Middleware(middleware.AdminAuth)")
	if start < 0 || end < start {
		t.Fatal("admin route groups not found in admin route source")
	}
	unauthenticated := regexp.MustCompile(`group\.Bind\([\w.]+\)`).FindAllString(source[start:end], -1)
	listed := 0
	for _, key := range ratelimit.ListedRoutes() {
		method, route, _ := strings.Cut(key, " ")
		if class, _ := ratelimit.Listed(method, route); class == ratelimit.ClassAdminAuth {
			listed++
		}
	}
	if len(unauthenticated) == 0 || len(unauthenticated) != listed {
		t.Fatalf("router binds %d unauthenticated admin routes but the rate limit table lists %d admin.auth routes: %v", len(unauthenticated), listed, unauthenticated)
	}
}

// 退出登录要在令牌已过期时也能调用，所以挂在后台认证中间件之前。
func TestLogoutRouteIsMountedBeforeAdminAuth(t *testing.T) {
	raw, err := readAdminSource()
	if err != nil {
		t.Fatal(err)
	}
	source := string(raw)
	logout := strings.Index(source, "group.Bind(common.Auth.Logout)")
	adminAuth := strings.Index(source, "group.Middleware(middleware.AdminAuth)")
	if logout < 0 || adminAuth < 0 || logout > adminAuth {
		t.Fatalf("logout must be bound before AdminAuth: logout=%d adminAuth=%d", logout, adminAuth)
	}
}
