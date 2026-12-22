package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// GetListReq 字典数据列表请求
type GetListReq struct {
	Filters       string `json:"filters" v:"max-length:8192#common.filters_too_long" dc:"额外筛选条件 JSON；仅接受对应列表支持的字段，条件之间为 AND"`
	SortBy        string `json:"sortBy" v:"max-length:64#list_filter.order_invalid"`
	SortDirection string `json:"sortDirection" v:"max-length:4#list_filter.order_invalid"`
	Value         string `json:"value" v:"max-length:200#dict.value_filter_too_long"`
	CreatedFrom   string `json:"createdFrom" v:"max-length:40#common.created_from_invalid"`
	CreatedTo     string `json:"createdTo" v:"max-length:40#common.created_to_invalid"`
	g.Meta        `path:"/list" method:"get" tags:"字典数据管理" summary:"获取字典数据列表"`
	Page          int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize      int    `json:"pageSize" d:"10" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
	DictType      string `json:"dictType" v:"max-length:64#dict.type_code_too_long"`
	Label         string `json:"label" v:"max-length:128#dict.label_too_long"`
	Status        int    `json:"status"`
}

// GetListRes 字典数据列表响应
type GetListRes struct {
	Items []Item `json:"items"`
	Total int    `json:"total"`
	// Builtin 所属字典是内置字典，只能改显示；Inherited 字典项来自平台，只读。
	Builtin   bool `json:"builtin"`
	Inherited bool `json:"inherited"`
}
