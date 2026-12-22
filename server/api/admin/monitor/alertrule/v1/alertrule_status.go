package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type StatusReq struct {
	g.Meta `path:"/alert-rules/status" method:"post" tags:"系统告警" summary:"修改告警规则状态"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#monitor.rule_ids_required|common.batch_limit"`
	Status int     `json:"status" v:"in:1,2#common.status_invalid"`
}

type StatusRes struct{}
