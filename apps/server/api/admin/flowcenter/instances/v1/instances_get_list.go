package v1

import (
	"github.com/gogf/gf/v2/frame/g"

	flowcenterapi "vogo/api/admin/flowcenter"
)

type GetListReq struct {
	g.Meta `path:"/instances" method:"get" tags:"流程中心" summary:"按参与身份或部门数据范围查询流程"`
	flowcenterapi.Query
	ExactTotal bool `json:"exactTotal" dc:"为 true 时总数数全（最多 10 秒，数不完仍返回 totalCapped）：页面拿到 totalCapped 后用同样的条件再请求一次，显示真实总数"`
}

type GetListRes struct {
	Items       []Instance `json:"items"`
	Total       int        `json:"total"`
	TotalCapped bool       `json:"totalCapped" dc:"总数超过 10000 条时为 true：total 停在 10000，只能翻看前 10000 条"`
}
