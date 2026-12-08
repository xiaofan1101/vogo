package admin

import (
	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/internal/controller/admin/monitor"
	"vogo/internal/middleware"
)

// monitorRoutes 注册系统监控（controller/admin/monitor）的接口：日志外发、性能诊断、操作日志、登录日志、定时任务、服务监控、在线用户。
func monitorRoutes(group *ghttp.RouterGroup) {
	// 日志外发
	group.Group("/log-forward", func(group *ghttp.RouterGroup) {
		group.Bind(monitor.LogForward.List)
		group.Bind(monitor.LogForward.Save)
		group.Bind(monitor.LogForward.Status)
		group.Bind(monitor.LogForward.Delete)
		group.Bind(monitor.LogForward.Test)
		group.Bind(monitor.LogForward.Resend)
		group.Bind(monitor.LogForward.Backlog)
		group.Bind(monitor.LogForward.Notices)
	})

	// 系统监控 → 性能诊断：按需采集 Server 实例的性能剖析，只有平台能用
	group.Group("/profiling", func(group *ghttp.RouterGroup) {
		group.Middleware(middleware.PlatformOnly)
		group.Bind(monitor.ServerProfiling.Targets)
		group.Bind(monitor.ServerProfiling.List)
		group.Bind(monitor.ServerProfiling.Collect)
		group.Bind(monitor.ServerProfiling.Analysis)
		group.Bind(monitor.ServerProfiling.Download)
		group.Bind(monitor.ServerProfiling.Delete)
	})

	// 操作日志
	group.Group("/oper-log", func(group *ghttp.RouterGroup) {
		group.Bind(monitor.OperLog.List)
		group.Bind(monitor.OperLog.Modules)
		group.Bind(monitor.OperLog.TenantActivities)
		group.Bind(monitor.OperLog.Delete)
		group.Bind(monitor.OperLog.Clean)
	})

	// 登录日志
	group.Group("/login-log", func(group *ghttp.RouterGroup) {
		group.Bind(monitor.LoginLog.List)
		group.Bind(monitor.LoginLog.Delete)
		group.Bind(monitor.LoginLog.Clean)
	})

	// 定时任务只属于平台。
	group.Group("/cron", func(group *ghttp.RouterGroup) {
		group.Middleware(middleware.PlatformOnly)
		group.Bind(monitor.Cron.List)
		group.Bind(monitor.Cron.Edit)
		group.Bind(monitor.Cron.Delete)
		group.Bind(monitor.Cron.SetStatus)
		group.Bind(monitor.Cron.RunNow)
		group.Bind(monitor.Cron.LogList)
		group.Bind(monitor.Cron.LogDetail)
		group.Bind(monitor.Cron.LogRetry)
		group.Bind(monitor.Cron.LogConfirm)
		group.Bind(monitor.Cron.Handlers)
		group.Bind(monitor.Cron.Preview)
		group.Bind(monitor.Cron.LogClear)
	})

	// 系统监控
	group.Group("/monitor", func(group *ghttp.RouterGroup) {
		group.Bind(monitor.Monitor.GetServerInfo)
		group.Bind(monitor.Monitor.Overview)
		group.Bind(monitor.Monitor.RequestTrend)
		group.Bind(monitor.Monitor.RequestModules)
		group.Bind(monitor.Monitor.SlowRoutes)
		group.Bind(monitor.Monitor.HostTrend)
		group.Bind(monitor.Monitor.AlertRuleList)
		group.Bind(monitor.Monitor.AlertRuleSave)
		group.Bind(monitor.Monitor.AlertRuleDelete)
		group.Bind(monitor.Monitor.AlertRuleStatus)
		group.Bind(monitor.Monitor.AlertRuleSilence)
		group.Bind(monitor.Monitor.AlertChannelTest)
		group.Bind(monitor.Monitor.AlertIncidentList)
		group.Bind(monitor.Monitor.AlertIncidentDetail)
		group.Bind(monitor.Monitor.AlertIncidentAcknowledge)
		group.Bind(monitor.Monitor.AlertIncidentResolve)
	})

	// 在线用户
	group.Group("/online", func(group *ghttp.RouterGroup) {
		group.Bind(monitor.Online.List)
		group.Bind(monitor.Online.Kick)
	})
}
