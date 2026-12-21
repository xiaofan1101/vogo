package api

import (
	"github.com/gogf/gf/v2/net/ghttp"

	commercecallback "vogo/internal/controller/admin/commerce/callback"
	tenantpublicconfig "vogo/internal/controller/admin/tenant/publicconfig"
	"vogo/internal/controller/api/attachment"
	"vogo/internal/controller/api/captcha"
	"vogo/internal/controller/api/config"
	"vogo/internal/controller/api/content"
	"vogo/internal/controller/api/developer"
	"vogo/internal/controller/api/docs"
	"vogo/internal/controller/api/health"
	"vogo/internal/controller/api/job"
	"vogo/internal/controller/api/member"
	"vogo/internal/middleware"
)

// Bind 注册 /api/v1 下的公开接口。
func Bind(group *ghttp.RouterGroup) {
	group.Bind(health.NewV1())
	group.Bind(captcha.NewV1())
	group.Bind(attachment.NewV1())
	group.Group("/tenant", func(group *ghttp.RouterGroup) {
		group.Bind(tenantpublicconfig.NewV1())
	})
	group.Group("/payment", func(group *ghttp.RouterGroup) {
		group.Bind(commercecallback.NewV1())
	})
	group.Bind(content.NewV1())
	group.Group("/", func(group *ghttp.RouterGroup) {
		group.Middleware(middleware.MemberBrowser)
		group.Bind(member.NewV1())
		group.Bind(developer.NewV1())
	})

	group.Bind(docs.NewV1())
	group.Bind(config.NewV1())
	group.Bind(job.NewV1())
}
