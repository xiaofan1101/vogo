package admin

import (
	"github.com/gogf/gf/v2/net/ghttp"

	flowcenterbot "vogo/internal/controller/admin/flowcenter/bot"
	flowcenterdefinitions "vogo/internal/controller/admin/flowcenter/definitions"
	flowcenterdelegation "vogo/internal/controller/admin/flowcenter/delegation"
	flowcenterhealth "vogo/internal/controller/admin/flowcenter/health"
	flowcenterinstances "vogo/internal/controller/admin/flowcenter/instances"
	flowcenteroptions "vogo/internal/controller/admin/flowcenter/options"
)

// flowCenterRoutes 注册流程中心（controller/admin/flowcenter）的接口。
func flowCenterRoutes(group *ghttp.RouterGroup) {
	group.Group("/flow-center", func(group *ghttp.RouterGroup) {
		group.Bind(flowcenterdefinitions.NewV1())
		group.Bind(flowcenteroptions.NewV1())
		group.Bind(flowcenterinstances.NewV1())
		group.Bind(flowcenterdelegation.NewV1())
		group.Bind(flowcenterhealth.NewV1())
		group.Bind(flowcenterbot.NewV1())
	})
}
