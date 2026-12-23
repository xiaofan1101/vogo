package v1

import (
	"github.com/gogf/gf/v2/frame/g"

	flowcenterapi "vogo/api/admin/flowcenter"

	"vogo/api/admin/common"
)

type GetListReq struct {
	g.Meta `path:"/instances" method:"get" tags:"流程中心" summary:"按参与身份或部门数据范围查询流程"`
	common.LargeListQuery
	flowcenterapi.Query
}

type GetListRes struct {
	Items       []Instance `json:"items"`
	Total       int        `json:"total"`
	TotalCapped bool       `json:"totalCapped" dc:"总数超过 10000 条时为 true：total 停在 10000，页面再带 exactTotal 请求真实总数"`
}
