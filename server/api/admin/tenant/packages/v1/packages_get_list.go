package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// GetListReq 套餐列表请求
type GetListReq struct {
	g.Meta        `path:"/list" method:"get" tags:"套餐管理" summary:"获取套餐列表"`
	SortBy        string `json:"sortBy" v:"max-length:64#list_filter.order_invalid"`
	SortDirection string `json:"sortDirection" v:"max-length:4#list_filter.order_invalid"`
	Page          int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize      int    `json:"pageSize" d:"10" v:"min:1|max:1000#common.page_size_too_small|common.page_size_max_1000"`
	Name          string `json:"name" v:"max-length:100#tenant.package_name_too_long"`
	Code          string `json:"code" v:"max-length:50#tenant.package_code_too_long"`
	Status        int    `json:"status"`
}

// GetListRes 套餐列表响应
type GetListRes struct {
	Items []Item `json:"items"`
	Total int    `json:"total"`
}
