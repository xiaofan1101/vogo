package model

type QueueOverviewItem struct {
	Queue                string `json:"queue"`
	Total                int    `json:"total"`
	Pending              int    `json:"pending"`
	Processing           int    `json:"processing"`
	Failed               int    `json:"failed"`
	OldestPendingSeconds int64  `json:"oldest_pending_seconds"`
	LatestError          string `json:"latest_error"`
}

type QueueOverviewOutput struct {
	Items []QueueOverviewItem
}

type QueueListInput struct {
	Page     int
	PageSize int
	Queue    string
	Status   string
	// Keyword 匹配队列项的对象编号或名称，不区分大小写；错误信息展示前会脱敏，不参与搜索。
	Keyword string
}

type QueueItem struct {
	Queue      string `json:"queue"`
	Id         int64  `json:"id"`
	Subject    string `json:"subject"`
	Status     string `json:"status"`
	RetryCount int    `json:"retry_count"`
	Error      string `json:"error"`
	CreatedAt  string `json:"created_at"`
	UpdatedAt  string `json:"updated_at"`
	CanRetry   bool   `json:"can_retry"`
	CanCancel  bool   `json:"can_cancel"`
}

type QueueListOutput struct {
	Items []QueueItem
	Total int
}
