package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type SearchReq struct {
	g.Meta   `path:"/docs/search" method:"get" tags:"文档中心" summary:"搜索公开文档"`
	TenantId string `json:"tenantId" v:"max-length:32#common.tenant_id_too_long"`
	Keyword  string `json:"q" v:"max-length:100#common.keyword_too_long"`
	Page     int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize int    `json:"pageSize" d:"20" v:"min:1|max:50#common.page_size_too_small|common.page_size_max_50"`
}

type SearchRes struct {
	Items []DocumentItem `json:"items"`
	Total int            `json:"total"`
}
