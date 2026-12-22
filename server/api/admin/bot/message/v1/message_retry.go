package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type RetryReq struct {
	g.Meta `path:"/retry" method:"post" tags:"机器人" summary:"重新发送失败的机器人消息"`
	IDs    []int64 `json:"ids" v:"required|max-length:100#common.batch_ids_required|common.batch_limit"`
}

type RetryRes struct{}
