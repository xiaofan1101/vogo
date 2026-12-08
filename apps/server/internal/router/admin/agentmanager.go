package admin

import (
	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/internal/controller/admin"
)

// agentManagerRoutes 注册Agent 中心（controller/admin/agentmanager）的租户侧接口；平台侧在平台控制面。
func agentManagerRoutes(group *ghttp.RouterGroup) {
	group.Group("/agent-manager", func(group *ghttp.RouterGroup) {
		group.Bind(admin.AgentManager.RuntimeEnvironmentList)
		group.Bind(admin.AgentManager.RuntimeEnvironmentOptions)
		group.Bind(admin.AgentManager.RuntimeEnvironmentSave)
		group.Bind(admin.AgentManager.RuntimeEnvironmentStatus)
		group.Bind(admin.AgentManager.RuntimeEnvironmentDelete)
		group.Bind(admin.AgentManager.NodeList)
		group.Bind(admin.AgentManager.NodeApprove)
		group.Bind(admin.AgentManager.NodeStatus)
		group.Bind(admin.AgentManager.NodeDrain)
		group.Bind(admin.AgentManager.NodeDelete)
		group.Bind(admin.AgentManager.ConfigurationList)
		group.Bind(admin.AgentManager.ConfigurationSave)
		group.Bind(admin.AgentManager.ConfigurationStatus)
		group.Bind(admin.AgentManager.ConfigurationPackage)
		group.Bind(admin.AgentManager.ConfigurationPackageReadiness)
		group.Bind(admin.AgentManager.ConfigurationSecretTest)
		group.Bind(admin.AgentManager.CertificateAuthorityList)
		group.Bind(admin.AgentManager.CertificateAuthoritySave)
		group.Bind(admin.AgentManager.CertificateAuthorityStatus)
		group.Bind(admin.AgentManager.CertificateAuthorityDelete)
		group.Bind(admin.AgentManager.DiagnosticList)
		group.Bind(admin.AgentManager.ProfilingTargets)
		group.Bind(admin.AgentManager.ProfilingList)
		group.Bind(admin.AgentManager.ProfilingCollect)
		group.Bind(admin.AgentManager.ProfilingAnalysis)
		group.Bind(admin.AgentManager.ProfilingDownload)
		group.Bind(admin.AgentManager.ProfilingDelete)
		group.Bind(admin.AgentManager.ConnectionList)
	})
}
