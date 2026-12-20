package v1

import (
	"github.com/gogf/gf/v2/frame/g"

	flowcenterapi "vogo/api/admin/flowcenter"
)

type HealthReq struct {
	g.Meta `path:"/health" method:"get" tags:"流程中心" summary:"分页检查定义或当前数据范围内的运行问题"`
	flowcenterapi.Query
}

type HealthRes struct {
	Items []Issue `json:"items"`
	Total int     `json:"total"`
}
