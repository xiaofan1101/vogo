package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// GetListReq 角色列表请求
type GetListReq struct {
	Filters       string `json:"filters" v:"max-length:8192#common.filters_too_long" dc:"额外筛选条件 JSON；仅接受对应列表支持的字段，条件之间为 AND"`
	SortBy        string `json:"sortBy" v:"max-length:64#list_filter.order_invalid"`
	SortDirection string `json:"sortDirection" v:"max-length:4#list_filter.order_invalid"`
	Code          string `json:"code" v:"max-length:200#role.code_filter_too_long"`
	DataScope     int    `json:"dataScope" v:"in:0,1,2,3,4#role.data_scope_invalid"`
	CreatedFrom   string `json:"createdFrom" v:"max-length:40#common.created_from_invalid"`
	CreatedTo     string `json:"createdTo" v:"max-length:40#common.created_to_invalid"`
	g.Meta        `path:"/list" method:"get" tags:"角色管理" summary:"获取角色列表"`
	Page          int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize      int    `json:"pageSize" d:"10" v:"min:1|max:1000#common.page_size_too_small|common.page_size_max_1000"`
	Name          string `json:"name" v:"max-length:64#role.name_too_long"`
	Status        int    `json:"status"`
}

// GetListRes 角色列表响应
type GetListRes struct {
	Items []Item `json:"items"`
	Total int    `json:"total"`
}
