package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// GetListReq 本租户订单列表请求
type GetListReq struct {
	g.Meta        `path:"/order/list" method:"get" tags:"我的套餐" summary:"查看本租户的订单"`
	SortBy        string `json:"sortBy" v:"max-length:64#list_filter.order_invalid"`
	SortDirection string `json:"sortDirection" v:"max-length:4#list_filter.order_invalid"`
	Page          int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize      int    `json:"pageSize" d:"10" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
	Status        int    `json:"status" v:"in:0,1,2,3#commerce.order_status_invalid" dc:"0 全部、1 待支付、2 已支付、3 已关闭"`
}

// GetListRes 本租户订单列表响应
type GetListRes struct {
	Items []Item `json:"items"`
	Total int    `json:"total"`
}
