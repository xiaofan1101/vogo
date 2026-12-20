package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type DismissReq struct {
	g.Meta `path:"/inbox/dismiss" method:"post" tags:"消息中心" summary:"移除收件箱消息"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#common.batch_ids_required|common.batch_limit"`
}

type DismissRes struct{}
