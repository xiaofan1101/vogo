package admin

import (
	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/internal/controller/admin"
)

// flowCenterRoutes 注册流程中心（controller/admin/flowcenter）的接口。
func flowCenterRoutes(group *ghttp.RouterGroup) {
	group.Group("/flow-center", func(group *ghttp.RouterGroup) {
		group.Bind(admin.FlowCenter.Definitions)
		group.Bind(admin.FlowCenter.Definition)
		group.Bind(admin.FlowCenter.SaveDefinition)
		group.Bind(admin.FlowCenter.Publish)
		group.Bind(admin.FlowCenter.Options)
		group.Bind(admin.FlowCenter.Instances)
		group.Bind(admin.FlowCenter.Detail)
		group.Bind(admin.FlowCenter.Start)
		group.Bind(admin.FlowCenter.Action)
		group.Bind(admin.FlowCenter.Delegation)
		group.Bind(admin.FlowCenter.SaveDelegation)
		group.Bind(admin.FlowCenter.Health)
	})
}
