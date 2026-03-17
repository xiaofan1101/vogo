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
					})

					group.Group("/menu", func(group *ghttp.RouterGroup) {
						group.Bind(admin.Menu.GetAllMenus)
					})
				})
			})

			s.Run()
			return nil
		},
	}
)
