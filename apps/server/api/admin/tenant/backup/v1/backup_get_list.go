package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// GetListReq 租户备份列表请求
type GetListReq struct {
	Filters       string `json:"filters" v:"max-length:8192#common.filters_too_long" dc:"额外筛选条件 JSON；仅接受对应列表支持的字段，条件之间为 AND"`
	SortBy        string `json:"sortBy" v:"max-length:64#list_filter.order_invalid"`
	SortDirection string `json:"sortDirection" v:"max-length:4#list_filter.order_invalid"`
	g.Meta        `path:"/list" method:"get" tags:"租户备份" summary:"获取租户备份列表"`
	Page          int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize      int    `json:"pageSize" d:"10" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
	TenantId      string `json:"tenantId" v:"max-length:32#common.tenant_id_too_long"`
	Status        string `json:"status" v:"max-length:16#backup.status_too_long"`
	Type          string `json:"type" v:"max-length:16#backup.type_too_long"`
}

// GetListRes 租户备份列表响应
type GetListRes struct {
	Items []Item `json:"items"`
	Total int    `json:"total"`
}
