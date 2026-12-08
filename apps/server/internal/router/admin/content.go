package admin

import (
	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/internal/controller/admin"
)

// contentRoutes 注册内容管理（controller/admin/content）的接口。
func contentRoutes(group *ghttp.RouterGroup) {
	// 内容管理
	group.Group("/cms", func(group *ghttp.RouterGroup) {
		group.Bind(admin.Cms.ArticleList)
		group.Bind(admin.Cms.ArticleEdit)
		group.Bind(admin.Cms.ArticleDelete)
		group.Bind(admin.Cms.ArticleStatus)
		group.Bind(admin.Cms.SiteGet)
		group.Bind(admin.Cms.SiteAppearance)
		group.Bind(admin.Cms.SiteSeo)
		group.Bind(admin.Cms.SiteSection)
		group.Bind(admin.Cms.DocumentCategoryList)
		group.Bind(admin.Cms.DocumentCategorySave)
		group.Bind(admin.Cms.DocumentCategoryDelete)
		group.Bind(admin.Cms.DocumentCategoryStatus)
		group.Bind(admin.Cms.DocumentList)
		group.Bind(admin.Cms.DocumentSave)
		group.Bind(admin.Cms.DocumentDelete)
		group.Bind(admin.Cms.DocumentStatus)
	})
}
