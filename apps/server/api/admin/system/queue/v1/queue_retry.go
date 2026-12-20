package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// RetryReq 把选中的失败项重新排队；任一项状态已变化时整批不生效
type RetryReq struct {
	g.Meta `path:"/retry" method:"post" tags:"业务队列" summary:"重试业务队列项"`
	Queue  string  `json:"queue" v:"required|in:attachment_delete,export_task,monitor_alert_delivery#queue.name_required|queue.name_invalid"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#queue.retry_required|common.batch_limit"`
}

type RetryRes struct{}
