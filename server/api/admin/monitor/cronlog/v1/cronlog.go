package v1

type Item struct {
	TaskId       int64  `json:"taskId,string"`
	TriggerKind  string `json:"triggerKind"`
	CreatedAt    string `json:"createdAt"`
	Id           int64  `json:"id,string"`
	TenantId     string `json:"tenantId"`
	TaskName     string `json:"taskName"`
	InvokeTarget string `json:"invokeTarget"`
	Status       int    `json:"status"`
	Error        string `json:"error"`
	Duration     int    `json:"duration"`
	StartedAt    string `json:"startedAt"`
	FinishedAt   string `json:"finishedAt"`
	RetryOf      int64  `json:"retryOf,string"`
	// ConfirmedBy 为 0 表示未人工确认；ConfirmRemark 是人工确认时的核对说明。
	ConfirmedBy   int64  `json:"confirmedBy,string"`
	ConfirmedAt   string `json:"confirmedAt"`
	ConfirmRemark string `json:"confirmRemark"`
}
