package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type PortalArticleListReq struct {
	g.Meta   `path:"/cms/articles" method:"get" tags:"官网" summary:"获取官网文章列表"`
	TenantId string `json:"tenantId" v:"max-length:32#common.tenant_id_too_long"`
	Host     string `json:"host" v:"max-length:255#content.host_too_long"`
	Page     int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize int    `json:"pageSize" d:"10" v:"min:1|max:50#common.page_size_too_small|common.page_size_max_50"`
	Keyword  string `json:"keyword" v:"max-length:100#common.keyword_too_long"`
}

type PortalArticleListRes struct {
	Items []CmsArticleSummaryItem `json:"items"`
	Total int                     `json:"total"`
}
