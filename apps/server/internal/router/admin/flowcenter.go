package admin

import (
	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/internal/controller/admin/flowcenter"
)

// flowCenterRoutes 注册流程中心（controller/admin/flowcenter）的接口。
func flowCenterRoutes(group *ghttp.RouterGroup) {
	group.Group("/flow-center", func(group *ghttp.RouterGroup) {
		group.Bind(flowcenter.FlowCenter.Definitions)
		group.Bind(flowcenter.FlowCenter.Definition)
		group.Bind(flowcenter.FlowCenter.SaveDefinition)
		group.Bind(flowcenter.FlowCenter.Publish)
		group.Bind(flowcenter.FlowCenter.Options)
		group.Bind(flowcenter.FlowCenter.Instances)
		group.Bind(flowcenter.FlowCenter.Detail)
		group.Bind(flowcenter.FlowCenter.Start)
		group.Bind(flowcenter.FlowCenter.Action)
		group.Bind(flowcenter.FlowCenter.Delegation)
		group.Bind(flowcenter.FlowCenter.SaveDelegation)
		group.Bind(flowcenter.FlowCenter.Health)
	})
}
