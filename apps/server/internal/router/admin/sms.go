package admin

import (
	"github.com/gogf/gf/v2/net/ghttp"

	smslog "vogo/internal/controller/admin/sms/log"
	smssms "vogo/internal/controller/admin/sms/sms"
	smstemplate "vogo/internal/controller/admin/sms/template"
)

// smsRoutes 注册短信中心（controller/admin/sms）的接口。
func smsRoutes(group *ghttp.RouterGroup) {
	// 短信中心
	group.Group("/sms", func(group *ghttp.RouterGroup) {
		group.Bind(smstemplate.NewV1())
		group.Bind(smssms.NewV1())
		group.Bind(smslog.NewV1())
	})
}
