package admin

import (
	"github.com/gogf/gf/v2/net/ghttp"

	agentmanagerplatformenvironment "vogo/internal/controller/admin/agentmanager/platformenvironment"
	agentmanagerplatformgatewaycertificate "vogo/internal/controller/admin/agentmanager/platformgatewaycertificate"
	agentmanagerplatformtenant "vogo/internal/controller/admin/agentmanager/platformtenant"
	commercechannels "vogo/internal/controller/admin/commerce/channels"
	commercecontract "vogo/internal/controller/admin/commerce/contract"
	commerceinvoice "vogo/internal/controller/admin/commerce/invoice"
	commerceorder "vogo/internal/controller/admin/commerce/order"
	commercepayment "vogo/internal/controller/admin/commerce/payment"
	commercepaymentconfig "vogo/internal/controller/admin/commerce/paymentconfig"
	commercerefund "vogo/internal/controller/admin/commerce/refund"
	devtoolcolumns "vogo/internal/controller/admin/devtool/columns"
	devtoolgen "vogo/internal/controller/admin/devtool/gen"
	devtooltables "vogo/internal/controller/admin/devtool/tables"
	tenantadmin "vogo/internal/controller/admin/tenant/admin"
	tenantbackup "vogo/internal/controller/admin/tenant/backup"
	tenantmemberrestore "vogo/internal/controller/admin/tenant/memberrestore"
	tenantpackages "vogo/internal/controller/admin/tenant/packages"
	tenantprovision "vogo/internal/controller/admin/tenant/provision"
	tenantpurged "vogo/internal/controller/admin/tenant/purged"
	tenantquota "vogo/internal/controller/admin/tenant/quota"
	tenantrenewrecords "vogo/internal/controller/admin/tenant/renewrecords"
	tenantrestore "vogo/internal/controller/admin/tenant/restore"
	tenanttenant "vogo/internal/controller/admin/tenant/tenant"
	"vogo/internal/middleware"
)

// platformRoutes 注册平台控制面：/admin/platform 下只给平台租户用的接口，整组挂 PlatformOnly。
func platformRoutes(group *ghttp.RouterGroup) {
	// 平台控制面
	group.Group("/platform", func(group *ghttp.RouterGroup) {
		group.Middleware(middleware.PlatformOnly)
		group.Group("/agent-manager", func(group *ghttp.RouterGroup) {
			group.Bind(agentmanagerplatformtenant.NewV1())
			group.Bind(agentmanagerplatformenvironment.NewV1())
			group.Bind(agentmanagerplatformgatewaycertificate.NewV1())
		})
		group.Group("/gen", func(group *ghttp.RouterGroup) {
			group.Middleware(middleware.DevToolsOutsideProduction)
			group.Bind(devtooltables.NewV1())
			group.Bind(devtoolcolumns.NewV1())
			group.Bind(devtoolgen.NewV1())
		})
		group.Group("/package", func(group *ghttp.RouterGroup) {
			group.Bind(tenantpackages.NewV1())
		})
		group.Group("/tenant", func(group *ghttp.RouterGroup) {
			group.Bind(tenanttenant.NewV1())
			group.Bind(tenantquota.NewV1())
			group.Bind(tenantrenewrecords.NewV1())
			group.Bind(tenantadmin.NewV1())
			group.Bind(tenantprovision.NewV1())
			group.Bind(tenantpurged.NewV1())
		})
		group.Group("/commerce", func(group *ghttp.RouterGroup) {
			group.Bind(commerceorder.NewV1())
			group.Bind(commercepayment.NewV1())
			group.Bind(commercechannels.NewV1())
			group.Bind(commercepaymentconfig.NewV1())
			group.Bind(commercerefund.NewV1())
			group.Bind(commerceinvoice.NewV1())
			group.Bind(commercecontract.NewV1())
		})
		group.Group("/backup", func(group *ghttp.RouterGroup) {
			group.Bind(tenantbackup.NewV1())
			group.Bind(tenantrestore.NewV1())
			group.Bind(tenantmemberrestore.NewV1())
		})
	})
}
