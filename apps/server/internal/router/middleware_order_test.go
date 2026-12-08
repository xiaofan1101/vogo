package router

import (
	"strings"
	"testing"
)

// 统一兜底在 router 注册：语句超时标记和全局限流位于统一响应之后、开放接口门禁之前（限流在凭据查库之前）。
// 后台中间件链的顺序由子包 admin 的测试检查。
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
	// 拒绝改写路由的请求头在请求体上限之前拦截，所有路由分组都经过它。
	assertOrder(
		"s.Use(middleware.RejectRoutingOverride)",
		"s.Use(middleware.RequestBodyLimit(",
	)
	assertOrder(
		"s.Use(middleware.ResponseHandler)",
		"s.Use(middleware.RequestStatementTimeout)",
		"s.Use(middleware.PublicRateLimit)",
		"s.Use(middleware.OpenAPIGuard)",
	)
}
