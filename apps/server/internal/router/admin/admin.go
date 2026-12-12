// Package admin 注册 /api/v1/admin 下的后台接口：各模块的路由放在与 controller/admin/<模块> 同名的文件里，
// 新增模块时新建一个文件，并在 Bind 里调用。
package admin

import (
	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/internal/controller/admin"
	"vogo/internal/controller/admin/common"
	"vogo/internal/middleware"
)

// Bind 先注册不需要登录的认证接口，再在认证、限流、操作日志、租户、权限等中间件之后按模块注册。
func Bind(group *ghttp.RouterGroup) {
	group.Group("/admin", func(group *ghttp.RouterGroup) {
		// 认证路由（无需登录）
		group.Group("/auth", func(group *ghttp.RouterGroup) {
			// 未登录的认证接口不经过字段权限守卫，同样拒绝重复参数和别名写法，参数解析与绑定结果一致。
			group.Middleware(middleware.RejectAmbiguousParams)
			group.Bind(common.Auth.Login)
			group.Bind(common.Auth.VerifyMfa)
			group.Bind(common.Auth.IdentityProviders)
			group.Bind(common.Auth.IdentityAuthorize)
			group.Bind(common.Auth.IdentityCallback)
			group.Bind(common.Auth.IdentitySAMLACS)
			group.Bind(common.Auth.IdentityPassword)
			group.Bind(common.Auth.Logout)
			group.Bind(common.Auth.PasswordResetOptions)
			group.Bind(common.Auth.PasswordResetSendCode)
			group.Bind(common.Auth.PasswordReset)
		})

		// 需要登录的路由
		group.Group("/", func(group *ghttp.RouterGroup) {
			group.Middleware(middleware.AdminAuth)
			group.Middleware(middleware.AdminRateLimit)
			group.Middleware(middleware.OperLog)
			group.Middleware(middleware.TenantResolver)
			group.Middleware(middleware.MaintenanceGuard)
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

			// 代码生成器生成的模块在 controller/admin 里登记，启动时按登记的前缀注册。
			for _, route := range admin.GeneratedRoutes() {
				route := route
				group.Group(route.Prefix, func(group *ghttp.RouterGroup) {
					for _, handler := range route.Handlers {
						group.Bind(handler)
					}
				})
			}
		})
	})
}
