package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type PortalArticleDetailReq struct {
	g.Meta   `path:"/cms/article/detail" method:"get" tags:"官网" summary:"获取官网文章详情"`
	TenantId string `json:"tenantId" v:"max-length:32#common.tenant_id_too_long"`
	Host     string `json:"host" v:"max-length:255#content.host_too_long"`
	Id       int64  `json:"id"`
	Slug     string `json:"slug" v:"max-length:220#content.article_identifier_too_long"`
}

type PortalArticleDetailRes struct {
	Item CmsArticleItem `json:"item"`
}
