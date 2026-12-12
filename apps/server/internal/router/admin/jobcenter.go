package admin

import (
	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/internal/controller/admin/jobcenter"
)

// jobCenterRoutes 注册分布式任务中心（controller/admin/jobcenter）的接口。
func jobCenterRoutes(group *ghttp.RouterGroup) {
	// 分布式任务中心
	group.Group("/job-center", func(group *ghttp.RouterGroup) {
		group.Bind(jobcenter.JobCenter.Overview)
		group.Bind(jobcenter.JobCenter.TaskEnvironmentOptions)
		group.Bind(jobcenter.JobCenter.JobScriptList)
		group.Bind(jobcenter.JobCenter.TaskAgentConfigurationList)
		group.Bind(jobcenter.JobCenter.TaskAgentConfigurationSave)
		group.Bind(jobcenter.JobCenter.TaskAgentConfigurationStatus)
		group.Bind(jobcenter.JobCenter.JobList)
		group.Bind(jobcenter.JobCenter.JobOptions)
		group.Bind(jobcenter.JobCenter.JobDetail)
		group.Bind(jobcenter.JobCenter.JobSave)
		group.Bind(jobcenter.JobCenter.JobDelete)
		group.Bind(jobcenter.JobCenter.JobStatus)
		group.Bind(jobcenter.JobCenter.JobTrigger)
		group.Bind(jobcenter.JobCenter.ExecutionList)
		group.Bind(jobcenter.JobCenter.ExecutionDetail)
		group.Bind(jobcenter.JobCenter.ExecutionShardAttempts)
		group.Bind(jobcenter.JobCenter.ExecutionShardResult)
		group.Bind(jobcenter.JobCenter.ExecutionCancel)
		group.Bind(jobcenter.JobCenter.ExecutionRetry)
		group.Bind(jobcenter.JobCenter.ExecutionLogs)
		group.Bind(jobcenter.JobCenter.ExecutionLogStream)
		group.Bind(jobcenter.JobCenter.AlertRuleList)
		group.Bind(jobcenter.JobCenter.AlertRuleSave)
		group.Bind(jobcenter.JobCenter.AlertRuleDelete)
		group.Bind(jobcenter.JobCenter.AlertRuleStatus)
		group.Bind(jobcenter.JobCenter.AlertEventList)
		group.Bind(jobcenter.JobCenter.AlertEventRetry)
		group.Bind(jobcenter.JobCenter.AlertEventCancel)
	})
}
