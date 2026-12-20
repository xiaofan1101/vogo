package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// GetListReq 订单列表请求
type GetListReq struct {
	g.Meta        `path:"/order/list" method:"get" tags:"商业化" summary:"获取租户订单列表"`
	SortBy        string `json:"sortBy" v:"max-length:64#list_filter.order_invalid"`
	SortDirection string `json:"sortDirection" v:"max-length:4#list_filter.order_invalid"`
	Page          int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize      int    `json:"pageSize" d:"10" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
	TenantId      string `json:"tenantId" v:"max-length:32#common.tenant_id_too_long"`
	Status        int    `json:"status"`
	OrderNo       string `json:"orderNo" v:"max-length:64#commerce.order_no_too_long"`
}

// GetListRes 订单列表响应
type GetListRes struct {
	Items []Item `json:"items"`
	Total int    `json:"total"`
}
