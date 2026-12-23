package v1

import (
	"github.com/gogf/gf/v2/frame/g"

	"vogo/api/admin/common"
)

type GetListReq struct {
	g.Meta `path:"/list" method:"get" tags:"导出任务" summary:"获取异步导出任务列表"`
	common.LargeListQuery
	SortBy        string `json:"sortBy" v:"max-length:64#list_filter.order_invalid"`
	SortDirection string `json:"sortDirection" v:"max-length:4#list_filter.order_invalid"`
	Page          int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize      int    `json:"pageSize" d:"10" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
	ExportType    string `json:"exportType" v:"max-length:64#export.type_too_long"`
	Status        string `json:"status" v:"max-length:16#export.status_too_long"`
	// All 为 true 时列出全部用户的导出任务，需要 system:export:audit 权限。
	All bool `json:"all"`
}

type GetListRes struct {
	Items       []Item `json:"items"`
	Total       int    `json:"total"`
	TotalCapped bool   `json:"totalCapped" dc:"总数超过 10000 条时为 true：total 停在 10000，页面再带 exactTotal 请求真实总数"`
}
