package admin

import (
	"github.com/gogf/gf/v2/net/ghttp"

	agentmanagercertificateauthority "vogo/internal/controller/admin/agentmanager/certificateauthority"
	agentmanagerconfiguration "vogo/internal/controller/admin/agentmanager/configuration"
	agentmanagerconnection "vogo/internal/controller/admin/agentmanager/connection"
	agentmanagerdiagnostic "vogo/internal/controller/admin/agentmanager/diagnostic"
	agentmanagerenvironment "vogo/internal/controller/admin/agentmanager/environment"
	agentmanagernode "vogo/internal/controller/admin/agentmanager/node"
	agentmanagerprofiling "vogo/internal/controller/admin/agentmanager/profiling"
)

// agentManagerRoutes 注册Agent中心（controller/admin/agentmanager）的租户侧接口；平台侧在平台控制面。
func agentManagerRoutes(group *ghttp.RouterGroup) {
	group.Group("/agent-manager", func(group *ghttp.RouterGroup) {
		group.Bind(agentmanagerenvironment.NewV1())
		group.Bind(agentmanagernode.NewV1())
		group.Bind(agentmanagerconfiguration.NewV1())
		group.Bind(agentmanagercertificateauthority.NewV1())
		group.Bind(agentmanagerdiagnostic.NewV1())
		group.Bind(agentmanagerprofiling.NewV1())
		group.Bind(agentmanagerconnection.NewV1())
	})
}
