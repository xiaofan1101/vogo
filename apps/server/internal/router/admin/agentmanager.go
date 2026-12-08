package admin

import (
	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/internal/controller/admin/agentmanager"
)

// agentManagerRoutes 注册Agent 中心（controller/admin/agentmanager）的租户侧接口；平台侧在平台控制面。
func agentManagerRoutes(group *ghttp.RouterGroup) {
	group.Group("/agent-manager", func(group *ghttp.RouterGroup) {
		group.Bind(agentmanager.AgentManager.RuntimeEnvironmentList)
		group.Bind(agentmanager.AgentManager.RuntimeEnvironmentOptions)
		group.Bind(agentmanager.AgentManager.RuntimeEnvironmentSave)
		group.Bind(agentmanager.AgentManager.RuntimeEnvironmentStatus)
		group.Bind(agentmanager.AgentManager.RuntimeEnvironmentDelete)
		group.Bind(agentmanager.AgentManager.NodeList)
		group.Bind(agentmanager.AgentManager.NodeApprove)
		group.Bind(agentmanager.AgentManager.NodeStatus)
		group.Bind(agentmanager.AgentManager.NodeDrain)
		group.Bind(agentmanager.AgentManager.NodeDelete)
		group.Bind(agentmanager.AgentManager.ConfigurationList)
		group.Bind(agentmanager.AgentManager.ConfigurationSave)
		group.Bind(agentmanager.AgentManager.ConfigurationStatus)
		group.Bind(agentmanager.AgentManager.ConfigurationPackage)
		group.Bind(agentmanager.AgentManager.ConfigurationPackageReadiness)
		group.Bind(agentmanager.AgentManager.ConfigurationSecretTest)
		group.Bind(agentmanager.AgentManager.CertificateAuthorityList)
		group.Bind(agentmanager.AgentManager.CertificateAuthoritySave)
		group.Bind(agentmanager.AgentManager.CertificateAuthorityStatus)
		group.Bind(agentmanager.AgentManager.CertificateAuthorityDelete)
		group.Bind(agentmanager.AgentManager.DiagnosticList)
		group.Bind(agentmanager.AgentManager.ProfilingTargets)
		group.Bind(agentmanager.AgentManager.ProfilingList)
		group.Bind(agentmanager.AgentManager.ProfilingCollect)
		group.Bind(agentmanager.AgentManager.ProfilingAnalysis)
		group.Bind(agentmanager.AgentManager.ProfilingDownload)
		group.Bind(agentmanager.AgentManager.ProfilingDelete)
		group.Bind(agentmanager.AgentManager.ConnectionList)
	})
}
