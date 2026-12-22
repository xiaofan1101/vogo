package admin

import (
	"github.com/gogf/gf/v2/net/ghttp"

	jobcenteragentconfigurations "vogo/internal/controller/admin/jobcenter/agentconfigurations"
	jobcenteralertevent "vogo/internal/controller/admin/jobcenter/alertevent"
	jobcenteralertrule "vogo/internal/controller/admin/jobcenter/alertrule"
	jobcenterenvironment "vogo/internal/controller/admin/jobcenter/environment"
	jobcenterexecution "vogo/internal/controller/admin/jobcenter/execution"
	jobcenterjob "vogo/internal/controller/admin/jobcenter/job"
	jobcenterjobscript "vogo/internal/controller/admin/jobcenter/jobscript"
	jobcenteroverview "vogo/internal/controller/admin/jobcenter/overview"
)

// jobCenterRoutes 注册分布式任务中心（controller/admin/jobcenter）的接口。
func jobCenterRoutes(group *ghttp.RouterGroup) {
	// 分布式任务中心
	group.Group("/job-center", func(group *ghttp.RouterGroup) {
		group.Bind(jobcenteroverview.NewV1())
		group.Bind(jobcenterenvironment.NewV1())
		group.Bind(jobcenterjobscript.NewV1())
		group.Bind(jobcenteragentconfigurations.NewV1())
		group.Bind(jobcenterjob.NewV1())
		group.Bind(jobcenterexecution.NewV1())
		group.Bind(jobcenteralertrule.NewV1())
		group.Bind(jobcenteralertevent.NewV1())
	})
}
