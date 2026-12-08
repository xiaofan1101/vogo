package admin

import (
	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/internal/controller/admin/sms"
)

// smsRoutes 注册短信中心（controller/admin/sms）的接口。
func smsRoutes(group *ghttp.RouterGroup) {
	// 短信中心
	group.Group("/sms", func(group *ghttp.RouterGroup) {
		group.Bind(sms.SMS.TemplateList)
		group.Bind(sms.SMS.TemplateSave)
		group.Bind(sms.SMS.TemplateDelete)
		group.Bind(sms.SMS.TemplateStatus)
		group.Bind(sms.SMS.Preview)
		group.Bind(sms.SMS.Send)
		group.Bind(sms.SMS.LogList)
	})
}
