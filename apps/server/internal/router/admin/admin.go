package admin

import (
	"github.com/gogf/gf/v2/net/ghttp"

	commonauth "vogo/internal/controller/admin/common/auth"
	"vogo/internal/middleware"
)

// Bind 先注册不需要登录的认证接口，再在认证、限流、操作日志、租户、权限等中间件之后按模块注册。
func Bind(group *ghttp.RouterGroup) {
	group.Group("/admin", func(group *ghttp.RouterGroup) {
		group.Middleware(middleware.AdminBrowser)
		// 认证路由（无需登录）
		group.Group("/auth", func(group *ghttp.RouterGroup) {
			// 未登录的认证接口不经过字段权限守卫，同样拒绝重复参数和别名写法，参数解析与绑定结果一致。
			group.Middleware(middleware.RejectAmbiguousParams)
			group.Bind(commonauth.NewV1())
		})

		// 需要登录的路由
		group.Group("/", func(group *ghttp.RouterGroup) {
			group.Middleware(middleware.AdminAuth)
			group.Middleware(middleware.AdminRateLimit)
			group.Middleware(middleware.OperLog)
			group.Middleware(middleware.TenantResolver)
			group.Middleware(middleware.AccountGuard)
			group.Middleware(middleware.Permission)
			group.Middleware(middleware.FieldPermission)

			flowCenterRoutes(group)
			systemRoutes(group)
			commonRoutes(group)
			agentManagerRoutes(group)
			serverCenterRoutes(group)
			configCenterRoutes(group)
			monitorRoutes(group)
			jobCenterRoutes(group)
			memberRoutes(group)
			contentRoutes(group)
			smsRoutes(group)
			tenantRoutes(group)
			platformRoutes(group)
			dashboardRoutes(group)

			generatedRoutes(group)
		})
	})
}
