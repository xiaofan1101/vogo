package admin

import (
	"github.com/gogf/gf/v2/net/ghttp"

	contentarticle "vogo/internal/controller/admin/content/article"
	contentcategory "vogo/internal/controller/admin/content/category"
	contentdoc "vogo/internal/controller/admin/content/doc"
	contentsite "vogo/internal/controller/admin/content/site"
)

// contentRoutes 注册内容管理（controller/admin/content）的接口。
func contentRoutes(group *ghttp.RouterGroup) {
	// 内容管理
	group.Group("/cms", func(group *ghttp.RouterGroup) {
		group.Bind(contentarticle.NewV1())
		group.Bind(contentsite.NewV1())
		group.Bind(contentcategory.NewV1())
		group.Bind(contentdoc.NewV1())
	})
}
