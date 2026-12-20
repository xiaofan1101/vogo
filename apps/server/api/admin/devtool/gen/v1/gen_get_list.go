package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// GetListReq 获取已保存的生成配置列表
type GetListReq struct {
	g.Meta        `path:"/list" method:"get" tags:"代码生成" summary:"生成配置列表"`
	SortBy        string `json:"sortBy" v:"max-length:64#list_filter.order_invalid"`
	SortDirection string `json:"sortDirection" v:"max-length:4#list_filter.order_invalid"`
	Page          int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize      int    `json:"pageSize" d:"10" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
	GenType       int    `json:"genType"`
	VarName       string `json:"varName" v:"max-length:255#devtool.var_name_too_long"`
	GenStatus     int    `json:"genStatus" d:"-1"`
}

type GetListRes struct {
	Items []Item `json:"items"`
	Total int    `json:"total"`
}
