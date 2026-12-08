package router

import (
	"regexp"
	"strings"
	"testing"

	"vogo/internal/library/ratelimit"
)

// 统一兜底在 router 注册：语句超时标记和全局限流位于统一响应之后、开放接口门禁之前（限流在凭据查库之前）；
// 后台限流紧跟后台认证，先于操作日志、租户解析和权限查询。
func TestRateLimitAndStatementTimeoutMiddlewareOrder(t *testing.T) {
	raw, err := readRouterSource()
	if err != nil {
		t.Fatal(err)
	}
	source := string(raw)
	assertOrder := func(fragments ...string) {
		t.Helper()
		previous := -1
		for _, fragment := range fragments {
			index := strings.Index(source, fragment)
			if index < 0 {
				t.Fatalf("router must register %s", fragment)
			}
			if index <= previous || strings.Count(source, fragment) != 1 {
				t.Fatalf("%s must be registered exactly once, after %s", fragment, fragments[0])
			}
			previous = index
		}
	}
	// 路径规范化紧跟请求号和业务上下文（两者不看路径），先于 CORS、开放接口门禁等全部按路径判断的中间件；
	// OPTIONS 在 CORS 结束，不进入限流和门禁。
	assertOrder(
		"s.Use(middleware.TraceID)",
		"s.Use(middleware.BusinessContext)",
		"s.Use(middleware.CORS)",
		"s.Use(middleware.RejectNonCanonicalPath)",
		"s.Use(middleware.PublicRateLimit)",
	)
	assertOrder(
		"s.Use(middleware.ResponseHandler)",
		"s.Use(middleware.RequestStatementTimeout)",
		"s.Use(middleware.PublicRateLimit)",
		"s.Use(middleware.OpenAPIGuard)",
	)
	assertOrder(
		"group.Middleware(middleware.AdminAuth)",
		"group.Middleware(middleware.AdminRateLimit)",
		"group.Middleware(middleware.OperLog)",
		"group.Middleware(middleware.TenantResolver)",
		"group.Middleware(middleware.Permission)",
	)
}

// 后台未登录的路由不经过 AdminRateLimit，只能由全局限流按 admin.auth 类别计数：新增这类路由时必须同步登记到类别表，
// 否则它会被当作需要登录的后台路由，两个限流中间件都不计数。
func TestUnauthenticatedAdminRoutesAreCountedByTheGlobalLimiter(t *testing.T) {
	raw, err := readRouterSource()
	if err != nil {
		t.Fatal(err)
	}
	source := string(raw)
	start := strings.Index(source, `group.Group("/admin"`)
	end := strings.Index(source, "group.Middleware(middleware.AdminAuth)")
	if start < 0 || end < start {
		t.Fatal("admin route groups not found in router source")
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
	raw, err := readRouterSource()
	if err != nil {
		t.Fatal(err)
	}
	source := string(raw)
	logout := strings.Index(source, "group.Bind(admin.Auth.Logout)")
	adminAuth := strings.Index(source, "group.Middleware(middleware.AdminAuth)")
	if logout < 0 || adminAuth < 0 || logout > adminAuth {
		t.Fatalf("logout must be bound before AdminAuth: logout=%d adminAuth=%d", logout, adminAuth)
	}
}
