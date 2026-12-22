package admin

import (
	"github.com/gogf/gf/v2/net/ghttp"

	alertbot "vogo/internal/controller/admin/alert/bot"
	botconfig "vogo/internal/controller/admin/bot/config"
	botmessage "vogo/internal/controller/admin/bot/message"
)

// botRoutes 注册机器人公共接口（controller/admin/bot）：各模块的机器人配置表单共用的操作、发送队列记录；以及告警机器人（controller/admin/alert）。
func botRoutes(group *ghttp.RouterGroup) {
	group.Group("/bot", func(group *ghttp.RouterGroup) {
		group.Group("/config", func(group *ghttp.RouterGroup) {
			group.Bind(botconfig.NewV1())
		})
		group.Group("/message", func(group *ghttp.RouterGroup) {
			group.Bind(botmessage.NewV1())
		})
	})
	group.Group("/alert/bot", func(group *ghttp.RouterGroup) {
		group.Bind(alertbot.NewV1())
	})
}
