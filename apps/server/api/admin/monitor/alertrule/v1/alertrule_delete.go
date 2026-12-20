package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type DeleteReq struct {
	g.Meta `path:"/alert-rules/delete" method:"post" tags:"系统告警" summary:"删除告警规则"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#monitor.rule_ids_required|common.batch_limit"`
}

type DeleteRes struct{}
