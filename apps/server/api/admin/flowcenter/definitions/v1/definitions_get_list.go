package v1

import (
	"github.com/gogf/gf/v2/frame/g"

	flowcenterapi "vogo/api/admin/flowcenter"
)

type GetListReq struct {
	g.Meta        `path:"/definitions" method:"get" tags:"流程中心" summary:"查询流程定义或获授权的发起目录"`
	SortBy        string `json:"sortBy" v:"max-length:64#list_filter.order_invalid"`
	SortDirection string `json:"sortDirection" v:"max-length:4#list_filter.order_invalid"`
	flowcenterapi.Query
}

type GetListRes struct {
	Items []Definition `json:"items"`
	Total int          `json:"total"`
}
