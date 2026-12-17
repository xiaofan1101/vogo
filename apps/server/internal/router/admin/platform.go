package admin

import (
	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/internal/controller/admin/agentmanager"
	"vogo/internal/controller/admin/commerce"
	"vogo/internal/controller/admin/devtool"
	"vogo/internal/controller/admin/tenant"
	"vogo/internal/middleware"
)

// platformRoutes 注册平台控制面：/admin/platform 下只给平台租户用的接口，整组挂 PlatformOnly。
func platformRoutes(group *ghttp.RouterGroup) {
	// 平台控制面
	group.Group("/platform", func(group *ghttp.RouterGroup) {
		group.Middleware(middleware.PlatformOnly)
		group.Group("/agent-manager", func(group *ghttp.RouterGroup) {
			group.Bind(agentmanager.AgentManager.PlatformTenantOptions)
			group.Bind(agentmanager.AgentManager.PlatformRuntimeEnvironmentList)
			group.Bind(agentmanager.AgentManager.PlatformRuntimeEnvironmentSave)
			group.Bind(agentmanager.AgentManager.PlatformRuntimeEnvironmentStatus)
			group.Bind(agentmanager.AgentManager.PlatformRuntimeEnvironmentDelete)
			group.Bind(agentmanager.AgentManager.PlatformGatewayCertificateStatus)
			group.Bind(agentmanager.AgentManager.PlatformGatewayCertificateSave)
		})
		group.Group("/gen", func(group *ghttp.RouterGroup) {
			group.Middleware(middleware.DevToolsOutsideProduction)
			group.Bind(devtool.Gen.TableList)
			group.Bind(devtool.Gen.ColumnList)
			group.Bind(devtool.Gen.CreateTable)
			group.Bind(devtool.Gen.List)
			group.Bind(devtool.Gen.Detail)
			group.Bind(devtool.Gen.Edit)
			group.Bind(devtool.Gen.Delete)
			group.Bind(devtool.Gen.SyncColumns)
			group.Bind(devtool.Gen.Preview)
			group.Bind(devtool.Gen.Execute)
			group.Bind(devtool.Gen.Selects)
		})
		group.Group("/package", func(group *ghttp.RouterGroup) {
			group.Bind(tenant.TenantPackage.List)
			group.Bind(tenant.TenantPackage.Detail)
			group.Bind(tenant.TenantPackage.Edit)
			group.Bind(tenant.TenantPackage.Delete)
			group.Bind(tenant.TenantPackage.SetStatus)
			group.Bind(tenant.TenantPackage.SyncPreview)
			group.Bind(tenant.TenantPackage.Sync)
		})
		group.Group("/tenant", func(group *ghttp.RouterGroup) {
			group.Bind(tenant.Tenant.List)
			group.Bind(tenant.Tenant.Detail)
			group.Bind(tenant.Tenant.Edit)
			group.Bind(tenant.Tenant.Delete)
			group.Bind(tenant.Tenant.BatchStatus)
			group.Bind(tenant.Tenant.SetStatus)
			group.Bind(tenant.Tenant.SetMaintenance)
			group.Bind(tenant.Tenant.SetPlatformMaintenance)
			group.Bind(tenant.Tenant.Archive)
			group.Bind(tenant.Tenant.QuotaEdit)
			group.Bind(tenant.Tenant.Stats)
			group.Bind(tenant.Tenant.Renew)
			group.Bind(tenant.Tenant.RenewRecords)
			group.Bind(tenant.Tenant.Admins)
			group.Bind(tenant.Tenant.ResetAdminPassword)
			group.Bind(tenant.Tenant.ProvisionList)
			group.Bind(tenant.Tenant.ProvisionRetry)
			group.Bind(tenant.Tenant.ProvisionCancel)
			group.Bind(tenant.Tenant.PurgedList)
		})
		group.Group("/commerce", func(group *ghttp.RouterGroup) {
			group.Bind(commerce.Commerce.OrderList)
			group.Bind(commerce.Commerce.OrderCreate)
			group.Bind(commerce.Commerce.OrderPay)
			group.Bind(commerce.Commerce.OrderClose)
			group.Bind(commerce.Commerce.OrderBatchClose)
			group.Bind(commerce.Commerce.PaymentList)
			group.Bind(commerce.Commerce.PaymentChannelList)
			group.Bind(commerce.Commerce.PaymentConfig)
			group.Bind(commerce.Commerce.PaymentConfigSave)
			group.Bind(commerce.Commerce.RefundList)
			group.Bind(commerce.Commerce.RefundCreate)
			group.Bind(commerce.Commerce.InvoiceList)
			group.Bind(commerce.Commerce.InvoiceApply)
			group.Bind(commerce.Commerce.InvoiceStatus)
			group.Bind(commerce.Commerce.ContractList)
			group.Bind(commerce.Commerce.ContractSave)
			group.Bind(commerce.Commerce.ContractStatus)
			group.Bind(commerce.Commerce.ContractBatchReview)
		})
		group.Group("/backup", func(group *ghttp.RouterGroup) {
			group.Bind(tenant.TenantBackup.List)
			group.Bind(tenant.TenantBackup.Export)
			group.Bind(tenant.TenantBackup.Restore)
			group.Bind(tenant.TenantBackup.RestoreList)
			group.Bind(tenant.TenantBackup.Download)
			group.Bind(tenant.TenantBackup.MemberRestoreCreate)
			group.Bind(tenant.TenantBackup.MemberRestoreList)
			group.Bind(tenant.TenantBackup.MemberRestoreDetail)
		})
	})
}
