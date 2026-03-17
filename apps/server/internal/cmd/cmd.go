package cmd

import (
	"context"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/os/gcmd"

	admin "vogo/internal/controller/admin"
	"vogo/internal/middleware"
)

var (
	Main = gcmd.Command{
		Name:  "main",
		Usage: "main",
		Brief: "Vogo 后台管理系统",
		Func: func(ctx context.Context, parser *gcmd.Parser) (err error) {
			s := g.Server()

			// 全局中间件
			s.Use(middleware.CORS)
			s.Use(middleware.ResponseHandler)

			// 公共路由（无需认证）
			s.Group("/common", func(group *ghttp.RouterGroup) {
				group.GET("/health", func(r *ghttp.Request) {
					r.Response.WriteJson(g.Map{"status": "ok"})
				})
			})

			// 后台管理路由
			s.Group("/admin", func(group *ghttp.RouterGroup) {
				// 认证路由（无需登录）
				group.Group("/auth", func(group *ghttp.RouterGroup) {
					group.Bind(admin.Auth.Login)
					group.Bind(admin.Auth.RefreshToken)
				})

				// 需要登录的路由
				group.Group("/", func(group *ghttp.RouterGroup) {
					group.Middleware(middleware.AdminAuth)
					group.Middleware(middleware.TenantResolver)

					group.Group("/auth", func(group *ghttp.RouterGroup) {
						group.Bind(admin.Auth.Logout)
						group.Bind(admin.Auth.GetAccessCodes)
					})

					group.Group("/user", func(group *ghttp.RouterGroup) {
						group.Bind(admin.User.GetUserInfo)
						group.Bind(admin.User.List)
						group.Bind(admin.User.Edit)
						group.Bind(admin.User.Delete)
						group.Bind(admin.User.SetStatus)
						group.Bind(admin.User.ResetPassword)
					})

					group.Group("/menu", func(group *ghttp.RouterGroup) {
						group.Bind(admin.Menu.GetAllMenus)
						group.Bind(admin.Menu.List)
						group.Bind(admin.Menu.Edit)
						group.Bind(admin.Menu.Delete)
					})

					group.Group("/dept", func(group *ghttp.RouterGroup) {
						group.Bind(admin.Dept.List)
						group.Bind(admin.Dept.Edit)
						group.Bind(admin.Dept.Delete)
					})

					group.Group("/post", func(group *ghttp.RouterGroup) {
						group.Bind(admin.Post.List)
						group.Bind(admin.Post.Edit)
						group.Bind(admin.Post.Delete)
						group.Bind(admin.Post.SetStatus)
					})

					group.Group("/role", func(group *ghttp.RouterGroup) {
						group.Bind(admin.Role.List)
						group.Bind(admin.Role.Edit)
						group.Bind(admin.Role.Delete)
						group.Bind(admin.Role.SetStatus)
						group.Bind(admin.Role.GetMenuIds)
					})
				})
			})

			s.Run()
			return nil
		},
	}
)
