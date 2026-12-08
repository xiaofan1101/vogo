package admin

import (
	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/internal/controller/admin"
	"vogo/internal/middleware"
)

// monitorRoutes 注册系统监控（controller/admin/monitor）的接口：日志外发、性能诊断、操作日志、登录日志、定时任务、服务监控、在线用户。
func monitorRoutes(group *ghttp.RouterGroup) {
	// 日志外发
	group.Group("/log-forward", func(group *ghttp.RouterGroup) {
		group.Bind(admin.LogForward.List)
		group.Bind(admin.LogForward.Save)
		group.Bind(admin.LogForward.Status)
		group.Bind(admin.LogForward.Delete)
		group.Bind(admin.LogForward.Test)
		group.Bind(admin.LogForward.Resend)
		group.Bind(admin.LogForward.Backlog)
		group.Bind(admin.LogForward.Notices)
	})

	// 系统监控 → 性能诊断：按需采集 Server 实例的性能剖析，只有平台能用
	group.Group("/profiling", func(group *ghttp.RouterGroup) {
		group.Middleware(middleware.PlatformOnly)
		group.Bind(admin.ServerProfiling.Targets)
		group.Bind(admin.ServerProfiling.List)
		group.Bind(admin.ServerProfiling.Collect)
		group.Bind(admin.ServerProfiling.Analysis)
		group.Bind(admin.ServerProfiling.Download)
		group.Bind(admin.ServerProfiling.Delete)
	})

	// 操作日志
	group.Group("/oper-log", func(group *ghttp.RouterGroup) {
		group.Bind(admin.OperLog.List)
		group.Bind(admin.OperLog.Modules)
		group.Bind(admin.OperLog.TenantActivities)
		group.Bind(admin.OperLog.Delete)
		group.Bind(admin.OperLog.Clean)
	})

	// 登录日志
	group.Group("/login-log", func(group *ghttp.RouterGroup) {
		group.Bind(admin.LoginLog.List)
		group.Bind(admin.LoginLog.Delete)
		group.Bind(admin.LoginLog.Clean)
	})

	// 定时任务只属于平台。
	group.Group("/cron", func(group *ghttp.RouterGroup) {
		group.Middleware(middleware.PlatformOnly)
		group.Bind(admin.Cron.List)
		group.Bind(admin.Cron.Edit)
		group.Bind(admin.Cron.Delete)
		group.Bind(admin.Cron.SetStatus)
		group.Bind(admin.Cron.RunNow)
		group.Bind(admin.Cron.LogList)
		group.Bind(admin.Cron.LogDetail)
		group.Bind(admin.Cron.LogRetry)
		group.Bind(admin.Cron.LogConfirm)
		group.Bind(admin.Cron.Handlers)
		group.Bind(admin.Cron.Preview)
		group.Bind(admin.Cron.LogClear)
	})

	// 系统监控
	group.Group("/monitor", func(group *ghttp.RouterGroup) {
		group.Bind(admin.Monitor.GetServerInfo)
		group.Bind(admin.Monitor.Overview)
		group.Bind(admin.Monitor.RequestTrend)
		group.Bind(admin.Monitor.RequestModules)
		group.Bind(admin.Monitor.SlowRoutes)
		group.Bind(admin.Monitor.HostTrend)
		group.Bind(admin.Monitor.AlertRuleList)
		group.Bind(admin.Monitor.AlertRuleSave)
		group.Bind(admin.Monitor.AlertRuleDelete)
		group.Bind(admin.Monitor.AlertRuleStatus)
		group.Bind(admin.Monitor.AlertRuleSilence)
		group.Bind(admin.Monitor.AlertChannelTest)
		group.Bind(admin.Monitor.AlertIncidentList)
		group.Bind(admin.Monitor.AlertIncidentDetail)
		group.Bind(admin.Monitor.AlertIncidentAcknowledge)
		group.Bind(admin.Monitor.AlertIncidentResolve)
	})

	// 在线用户
	group.Group("/online", func(group *ghttp.RouterGroup) {
		group.Bind(admin.Online.List)
		group.Bind(admin.Online.Kick)
	})
}
