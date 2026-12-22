package v1

// Item 是发送队列里的一条消息。
type Item struct {
	ID           int64  `json:"id,string"`
	SourceKind   string `json:"sourceKind" dc:"来源模块"`
	Platform     string `json:"platform"`
	TargetKind   string `json:"targetKind" dc:"webhook 群机器人地址，group 应用所在的群，user 私信"`
	ReceiverName string `json:"receiverName"`
	Title        string `json:"title"`
	Status       string `json:"status"`
	Attempts     int    `json:"attempts"`
	Error        string `json:"error"`
	ScheduledAt  string `json:"scheduledAt"`
	SentAt       string `json:"sentAt"`
	CreatedAt    string `json:"createdAt"`
}
