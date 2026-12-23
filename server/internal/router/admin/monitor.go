package admin

import (
	"github.com/gogf/gf/v2/net/ghttp"

	monitoralertincident "vogo/internal/controller/admin/monitor/alertincident"
	monitoralertrule "vogo/internal/controller/admin/monitor/alertrule"
	monitorcron "vogo/internal/controller/admin/monitor/cron"
	monitorcronlog "vogo/internal/controller/admin/monitor/cronlog"
	monitorlogforward "vogo/internal/controller/admin/monitor/logforward"
	monitorloginlog "vogo/internal/controller/admin/monitor/loginlog"
	monitormonitor "vogo/internal/controller/admin/monitor/monitor"
	monitoronline "vogo/internal/controller/admin/monitor/online"
	monitoroperlog "vogo/internal/controller/admin/monitor/operlog"
	monitorprofiling "vogo/internal/controller/admin/monitor/profiling"
	monitorrequests "vogo/internal/controller/admin/monitor/requests"
	"vogo/internal/middleware"
)

// monitorRoutes 注册系统监控（controller/admin/monitor）的接口：日志外发、性能诊断、操作日志、登录日志、定时任务、服务监控、在线用户。
func monitorRoutes(group *ghttp.RouterGroup) {
	// 日志外发
	group.Group("/log-forward", func(group *ghttp.RouterGroup) {
		group.Bind(monitorlogforward.NewV1())
	})

	// Server中心 → Server诊断：按需采集 Server 实例的性能剖析，只有平台能用
	group.Group("/profiling", func(group *ghttp.RouterGroup) {
		group.Middleware(middleware.PlatformOnly)
		group.Bind(monitorprofiling.NewV1())
	})

	// 操作日志和登录日志只能查看，没有删除、清空接口：日志谁都删不掉，只由系统清理超过保留天数的部分。
	group.Group("/oper-log", func(group *ghttp.RouterGroup) {
		group.Bind(monitoroperlog.NewV1())
	})

	group.Group("/login-log", func(group *ghttp.RouterGroup) {
		group.Bind(monitorloginlog.NewV1())
	})

	// 定时任务只属于平台。
	group.Group("/cron", func(group *ghttp.RouterGroup) {
		group.Middleware(middleware.PlatformOnly)
		group.Bind(monitorcron.NewV1())
		group.Bind(monitorcronlog.NewV1())
	})

	// 系统监控
	group.Group("/monitor", func(group *ghttp.RouterGroup) {
		group.Bind(monitormonitor.NewV1())
		group.Bind(monitorrequests.NewV1())
		group.Bind(monitoralertrule.NewV1())
		group.Bind(monitoralertincident.NewV1())
	})

	// 在线用户
	group.Group("/online", func(group *ghttp.RouterGroup) {
		group.Bind(monitoronline.NewV1())
	})
}
