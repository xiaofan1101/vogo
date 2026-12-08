package admin

import (
	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/internal/controller/admin/content"
)

// contentRoutes 注册内容管理（controller/admin/content）的接口。
func contentRoutes(group *ghttp.RouterGroup) {
	// 内容管理
	group.Group("/cms", func(group *ghttp.RouterGroup) {
		group.Bind(content.Cms.ArticleList)
		group.Bind(content.Cms.ArticleEdit)
		group.Bind(content.Cms.ArticleDelete)
		group.Bind(content.Cms.ArticleStatus)
		group.Bind(content.Cms.SiteGet)
		group.Bind(content.Cms.SiteAppearance)
		group.Bind(content.Cms.SiteSeo)
		group.Bind(content.Cms.SiteSection)
		group.Bind(content.Cms.DocumentCategoryList)
		group.Bind(content.Cms.DocumentCategorySave)
		group.Bind(content.Cms.DocumentCategoryDelete)
		group.Bind(content.Cms.DocumentCategoryStatus)
		group.Bind(content.Cms.DocumentList)
		group.Bind(content.Cms.DocumentSave)
		group.Bind(content.Cms.DocumentDelete)
		group.Bind(content.Cms.DocumentStatus)
	})
}
