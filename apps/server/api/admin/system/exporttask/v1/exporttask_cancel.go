package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type CancelReq struct {
	g.Meta `path:"/cancel" method:"post" tags:"导出任务" summary:"取消异步导出任务"`

	Ids         []int64 `json:"ids" v:"required|max-length:100#common.batch_ids_required|common.batch_limit"`
	PendingOnly bool    `json:"pendingOnly" dc:"仅取消排队中的任务，多条时强制开启"`
}

type CancelRes struct{}
