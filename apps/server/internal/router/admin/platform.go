package admin

import (
	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/internal/controller/admin"
	"vogo/internal/middleware"
)

// platformRoutes 注册平台控制面：/admin/platform 下只给平台租户用的接口，整组挂 PlatformOnly。
func platformRoutes(group *ghttp.RouterGroup) {
	// 平台控制面
	group.Group("/platform", func(group *ghttp.RouterGroup) {
		group.Middleware(middleware.PlatformOnly)
		group.Group("/agent-manager", func(group *ghttp.RouterGroup) {
			group.Bind(admin.AgentManager.PlatformTenantOptions)
			group.Bind(admin.AgentManager.PlatformRuntimeEnvironmentList)
			group.Bind(admin.AgentManager.PlatformRuntimeEnvironmentSave)
			group.Bind(admin.AgentManager.PlatformRuntimeEnvironmentStatus)
			group.Bind(admin.AgentManager.PlatformRuntimeEnvironmentDelete)
			group.Bind(admin.AgentManager.PlatformGatewayCertificateStatus)
			group.Bind(admin.AgentManager.PlatformGatewayCertificateSave)
		})
		group.Group("/gen", func(group *ghttp.RouterGroup) {
			group.Middleware(middleware.DevToolsOutsideProduction)
			group.Bind(admin.Gen.TableList)
			group.Bind(admin.Gen.ColumnList)
			group.Bind(admin.Gen.CreateTable)
			group.Bind(admin.Gen.List)
			group.Bind(admin.Gen.Detail)
			group.Bind(admin.Gen.Edit)
			group.Bind(admin.Gen.Delete)
			group.Bind(admin.Gen.SyncColumns)
			group.Bind(admin.Gen.Preview)
			group.Bind(admin.Gen.Execute)
			group.Bind(admin.Gen.Selects)
		})
		group.Group("/package", func(group *ghttp.RouterGroup) {
			group.Bind(admin.TenantPackage.List)
			group.Bind(admin.TenantPackage.Detail)
			group.Bind(admin.TenantPackage.Edit)
			group.Bind(admin.TenantPackage.Delete)
			group.Bind(admin.TenantPackage.SetStatus)
			group.Bind(admin.TenantPackage.SyncPreview)
			group.Bind(admin.TenantPackage.Sync)
		})
		group.Group("/tenant", func(group *ghttp.RouterGroup) {
			group.Bind(admin.Tenant.List)
			group.Bind(admin.Tenant.Detail)
			group.Bind(admin.Tenant.Edit)
			group.Bind(admin.Tenant.Delete)
			group.Bind(admin.Tenant.SetStatus)
			group.Bind(admin.Tenant.QuotaEdit)
			group.Bind(admin.Tenant.Stats)
			group.Bind(admin.Tenant.Renew)
			group.Bind(admin.Tenant.RenewRecords)
			group.Bind(admin.Tenant.Admins)
			group.Bind(admin.Tenant.ResetAdminPassword)
		})
		group.Group("/commerce", func(group *ghttp.RouterGroup) {
			group.Bind(admin.Commerce.OrderList)
			group.Bind(admin.Commerce.OrderCreate)
			group.Bind(admin.Commerce.OrderPay)
			group.Bind(admin.Commerce.OrderClose)
			group.Bind(admin.Commerce.PaymentList)
			group.Bind(admin.Commerce.PaymentChannelList)
			group.Bind(admin.Commerce.PaymentConfig)
			group.Bind(admin.Commerce.PaymentConfigSave)
			group.Bind(admin.Commerce.RefundList)
			group.Bind(admin.Commerce.RefundCreate)
			group.Bind(admin.Commerce.InvoiceList)
			group.Bind(admin.Commerce.InvoiceApply)
			group.Bind(admin.Commerce.InvoiceStatus)
			group.Bind(admin.Commerce.ContractList)
			group.Bind(admin.Commerce.ContractSave)
			group.Bind(admin.Commerce.ContractStatus)
		})
		group.Group("/backup", func(group *ghttp.RouterGroup) {
			group.Bind(admin.TenantBackup.List)
			group.Bind(admin.TenantBackup.Export)
			group.Bind(admin.TenantBackup.Restore)
			group.Bind(admin.TenantBackup.Download)
		})
	})
}
