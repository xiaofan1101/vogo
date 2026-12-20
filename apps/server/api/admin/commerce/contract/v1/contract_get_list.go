package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// GetListReq 合同列表请求
type GetListReq struct {
	g.Meta        `path:"/contract/list" method:"get" tags:"商业化" summary:"获取合同列表"`
	SortBy        string `json:"sortBy" v:"max-length:64#list_filter.order_invalid"`
	SortDirection string `json:"sortDirection" v:"max-length:4#list_filter.order_invalid"`
	Page          int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize      int    `json:"pageSize" d:"10" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
	TenantId      string `json:"tenantId" v:"max-length:32#common.tenant_id_too_long"`
	Status        string `json:"status" v:"max-length:16#commerce.contract_status_too_long"`
}

// GetListRes 合同列表响应
type GetListRes struct {
	Items []Item `json:"items"`
	Total int    `json:"total"`
}
