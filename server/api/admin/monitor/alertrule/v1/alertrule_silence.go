package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type SilenceReq struct {
	g.Meta `path:"/alert-rules/silence" method:"post" tags:"系统告警" summary:"静默告警规则"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#common.batch_ids_required|common.batch_limit"`
	Until  string  `json:"until" v:"max-length:40#monitor.silenced_until_invalid"`
}

type SilenceRes struct{}
