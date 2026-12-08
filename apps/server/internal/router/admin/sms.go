package admin

import (
	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/internal/controller/admin"
)

// smsRoutes 注册短信中心（controller/admin/sms）的接口。
func smsRoutes(group *ghttp.RouterGroup) {
	// 短信中心
	group.Group("/sms", func(group *ghttp.RouterGroup) {
		group.Bind(admin.SMS.TemplateList)
		group.Bind(admin.SMS.TemplateSave)
		group.Bind(admin.SMS.TemplateDelete)
		group.Bind(admin.SMS.TemplateStatus)
		group.Bind(admin.SMS.Preview)
		group.Bind(admin.SMS.Send)
		group.Bind(admin.SMS.LogList)
	})
}
