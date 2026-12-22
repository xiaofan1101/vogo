package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type DeleteReq struct {
	g.Meta `path:"/delete" method:"post" tags:"告警机器人" summary:"删除告警机器人；还有告警规则在用时拒绝"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#common.batch_ids_required|common.batch_limit"`
}

type DeleteRes struct{}
