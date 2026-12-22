package admin

import (
	"github.com/gogf/gf/v2/net/ghttp"

	dashboarddashboard "vogo/internal/controller/admin/dashboard/dashboard"
)

// dashboardRoutes 注册工作台统计（controller/admin/dashboard）的接口。
func dashboardRoutes(group *ghttp.RouterGroup) {
	// Dashboard
	group.Group("/dashboard", func(group *ghttp.RouterGroup) {
		group.Bind(dashboarddashboard.NewV1())
	})
}
