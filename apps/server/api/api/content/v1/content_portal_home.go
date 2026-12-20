package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type PortalHomeReq struct {
	g.Meta   `path:"/cms/home" method:"get" tags:"官网" summary:"获取官网首页内容"`
	TenantId string `json:"tenantId" v:"max-length:32#common.tenant_id_too_long"`
	Host     string `json:"host" v:"max-length:255#content.host_too_long"`
}

// PortalHomeRes 是官网首页内容；HasDocs 表示有公开的文档（启用的文档分类下有已发布的文档），门户据此显示「文档中心」入口。
type PortalHomeRes struct {
	Site     PortalSiteConfigRes     `json:"site"`
	Seo      PortalHomeSeo           `json:"seo"`
	Blocks   []CmsBlockItem          `json:"blocks"`
	Articles []CmsArticleSummaryItem `json:"articles"`
	HasDocs  bool                    `json:"hasDocs"`
}
