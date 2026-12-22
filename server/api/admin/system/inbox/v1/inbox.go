package v1

type Item struct {
	SourceKind string `json:"sourceKind"`
	Id         int64  `json:"id,string"`
	NoticeId   int64  `json:"noticeId,string"`
	Title      string `json:"title"`
	Content    string `json:"content"`
	Type       int    `json:"type"`
	IsRead     bool   `json:"isRead"`
	CreatedAt  string `json:"createdAt"`

	FlowInstanceId string `json:"flowInstanceId" dc:"流程消息对应的流程实例编号，可直接打开流程详情；其他消息为空"`
}
