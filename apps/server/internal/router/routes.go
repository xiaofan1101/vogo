package router

import (
	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/internal/middleware"
	"vogo/internal/router/admin"
	"vogo/internal/router/api"
	systemconfig "vogo/internal/service/system/config"
)

// Bind 注册全局中间件、接口文档和全部接口路由：/api/v1 下的公开接口在子包 api，后台接口在子包 admin
// （按模块分文件）。中间件和路由组的顺序决定了鉴权、限流、租户上下文等的挂载位置，改动时保持顺序，并让 router 下的路由契约测试通过。
func Bind(s *ghttp.Server) {
	// 全局中间件
	s.Use(middleware.TraceID)
	s.Use(middleware.BusinessContext)
	s.Use(middleware.CORS)
	// 不规范的路径（连续斜杠、. 段、编码斜杠）在 CORS 之后、其他按路径判断的中间件之前拒绝：CORS 只决定响应头且
	// 预检在那里结束，放在它之后，跨域调用方才能读到 400 的原因。
	s.Use(middleware.RejectNonCanonicalPath)
	s.Use(middleware.Telemetry)
	s.Use(middleware.ResponseHandler)
	// 全局 IP 黑名单：接口在统一响应之后（拒绝时按统一格式返回 403）、限流和认证之前拦截；
	// 页面和静态文件不经过中间件，在服务器最外层拦截。
	s.Use(middleware.IPBlocklist(systemconfig.Config().IPBlocklist))
	s.SetHandler(middleware.BlockListedPages(s.ServeHTTP, systemconfig.Config().IPBlocklist))
	s.Use(middleware.RejectRoutingOverride)
	s.Use(middleware.RequestBodyLimit(systemconfig.Config().RequestBodyLimits))
	s.Use(middleware.RequestStatementTimeout)
	s.Use(middleware.PublicRateLimit)
	s.Use(middleware.OpenAPIGuard)
	bindAPIReference(s)

	// API v1 路由。官网公开接口直接挂在 /api/v1，后台接口挂在 /api/v1/admin。
	s.Group("/api/v1", func(group *ghttp.RouterGroup) {
		api.Bind(group)
		admin.Bind(group)
	})
}
