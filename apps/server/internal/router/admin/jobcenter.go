package admin

import (
	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/internal/controller/admin"
)

// jobCenterRoutes 注册分布式任务中心（controller/admin/jobcenter）的接口。
func jobCenterRoutes(group *ghttp.RouterGroup) {
	// 分布式任务中心
	group.Group("/job-center", func(group *ghttp.RouterGroup) {
		group.Bind(admin.JobCenter.Overview)
		group.Bind(admin.JobCenter.TaskEnvironmentOptions)
		group.Bind(admin.JobCenter.TaskAgentConfigurationList)
		group.Bind(admin.JobCenter.TaskAgentConfigurationSave)
		group.Bind(admin.JobCenter.TaskAgentConfigurationStatus)
		group.Bind(admin.JobCenter.JobList)
		group.Bind(admin.JobCenter.JobOptions)
		group.Bind(admin.JobCenter.JobDetail)
		group.Bind(admin.JobCenter.JobSave)
		group.Bind(admin.JobCenter.JobDelete)
		group.Bind(admin.JobCenter.JobStatus)
		group.Bind(admin.JobCenter.JobTrigger)
		group.Bind(admin.JobCenter.ExecutionList)
		group.Bind(admin.JobCenter.ExecutionDetail)
		group.Bind(admin.JobCenter.ExecutionShardAttempts)
		group.Bind(admin.JobCenter.ExecutionShardResult)
		group.Bind(admin.JobCenter.ExecutionCancel)
		group.Bind(admin.JobCenter.ExecutionRetry)
		group.Bind(admin.JobCenter.ExecutionLogs)
		group.Bind(admin.JobCenter.ExecutionLogStream)
		group.Bind(admin.JobCenter.AlertRuleList)
		group.Bind(admin.JobCenter.AlertRuleSave)
		group.Bind(admin.JobCenter.AlertRuleDelete)
		group.Bind(admin.JobCenter.AlertRuleStatus)
		group.Bind(admin.JobCenter.AlertEventList)
		group.Bind(admin.JobCenter.AlertEventRetry)
		group.Bind(admin.JobCenter.AlertEventCancel)
	})
}
