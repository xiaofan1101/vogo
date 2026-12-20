package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type AcknowledgeReq struct {
	g.Meta `path:"/alert-incidents/acknowledge" method:"post" tags:"系统告警" summary:"确认告警事件"`

	Ids []int64 `json:"ids" v:"required|max-length:100#common.batch_ids_required|common.batch_limit"`
}

type AcknowledgeRes struct{}
