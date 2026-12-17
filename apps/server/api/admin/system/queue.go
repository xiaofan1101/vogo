package system

import "github.com/gogf/gf/v2/frame/g"

type QueueOverviewReq struct {
	g.Meta `path:"/overview" method:"get" tags:"业务队列" summary:"获取业务队列概览"`
}

type QueueOverviewItem struct {
	Queue                string `json:"queue"`
	Total                int    `json:"total"`
	Pending              int    `json:"pending"`
	Processing           int    `json:"processing"`
	Failed               int    `json:"failed"`
	OldestPendingSeconds int64  `json:"oldestPendingSeconds"`
	LatestError          string `json:"latestError"`
}

type QueueOverviewRes struct {
	Items []QueueOverviewItem `json:"items"`
}

type QueueListReq struct {
	g.Meta   `path:"/list" method:"get" tags:"业务队列" summary:"获取业务队列明细"`
	Page     int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize int    `json:"pageSize" d:"10" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
	Queue    string `json:"queue" v:"required|in:attachment_delete,export_task,monitor_alert_delivery#queue.name_required|queue.name_invalid"`
	Status   string `json:"status" v:"max-length:16#queue.status_too_long"`
	// Keyword 匹配对象编号或名称；错误信息不参与搜索
	Keyword string `json:"keyword" v:"max-length:100#common.keyword_too_long"`
}

type QueueItem struct {
	Queue      string `json:"queue"`
	Id         int64  `json:"id,string"`
	Subject    string `json:"subject"`
	Status     string `json:"status"`
	RetryCount int    `json:"retryCount"`
	Error      string `json:"error"`
	CreatedAt  string `json:"createdAt"`
	UpdatedAt  string `json:"updatedAt"`
	CanRetry   bool   `json:"canRetry"`
	CanCancel  bool   `json:"canCancel"`
}

type QueueListRes struct {
	Items []QueueItem `json:"items"`
	Total int         `json:"total"`
}

// QueueRetryReq 把选中的失败项重新排队；任一项状态已变化时整批不生效
type QueueRetryReq struct {
	g.Meta `path:"/retry" method:"post" tags:"业务队列" summary:"重试业务队列项"`
	Queue  string  `json:"queue" v:"required|in:attachment_delete,export_task,monitor_alert_delivery#queue.name_required|queue.name_invalid"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#queue.retry_required|common.batch_limit"`
}

type QueueRetryRes struct{}

type QueueCancelReq struct {
	g.Meta      `path:"/cancel" method:"post" tags:"业务队列" summary:"取消业务队列项"`
	Queue       string  `json:"queue" v:"required|in:attachment_delete,export_task,monitor_alert_delivery#queue.name_required|queue.name_invalid"`
	Ids         []int64 `json:"ids" v:"required|max-length:100#common.batch_ids_required|common.batch_limit"`
	PendingOnly bool    `json:"pendingOnly" dc:"仅取消等待中的记录，多条时强制开启"`
}

type QueueCancelRes struct{}
