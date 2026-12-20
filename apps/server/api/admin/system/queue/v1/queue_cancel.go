package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type CancelReq struct {
	g.Meta      `path:"/cancel" method:"post" tags:"业务队列" summary:"取消业务队列项"`
	Queue       string  `json:"queue" v:"required|in:attachment_delete,export_task,monitor_alert_delivery#queue.name_required|queue.name_invalid"`
	Ids         []int64 `json:"ids" v:"required|max-length:100#common.batch_ids_required|common.batch_limit"`
	PendingOnly bool    `json:"pendingOnly" dc:"仅取消等待中的记录，多条时强制开启"`
}

type CancelRes struct{}
