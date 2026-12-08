package admin

import (
	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/internal/controller/admin"
)

// tenantRoutes 注册普通租户查看套餐、导出本租户数据（controller/admin/tenant）的接口；租户管理本身在平台控制面。
func tenantRoutes(group *ghttp.RouterGroup) {
	// 我的套餐：普通租户查看本租户套餐、订单并申请续费（平台租户调用时服务端拒绝）
	group.Group("/subscription", func(group *ghttp.RouterGroup) {
		group.Bind(admin.TenantSubscription.Overview)
		group.Bind(admin.TenantSubscription.OrderList)
		group.Bind(admin.TenantSubscription.Renew)
		group.Bind(admin.TenantSubscription.OrderCancel)
	})

	// 数据导出：普通租户导出本租户的全部数据和附件（平台租户调用时服务端拒绝）
	group.Group("/data-export", func(group *ghttp.RouterGroup) {
		group.Bind(admin.TenantDataExport.List)
		group.Bind(admin.TenantDataExport.Create)
		group.Bind(admin.TenantDataExport.Download)
	})
}
