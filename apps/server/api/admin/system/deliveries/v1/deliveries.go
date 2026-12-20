package v1

type NotificationDeliveryItem struct {
	Id             int64  `json:"id,string"`
	NoticeId       int64  `json:"noticeId,string"`
	Title          string `json:"title"`
	UserName       string `json:"userName"`
	ReceiverMasked string `json:"receiverMasked"`
	Channel        string `json:"channel"`
	Status         string `json:"status"`
	Attempts       int    `json:"attempts"`
	Error          string `json:"error"`
	CreatedAt      string `json:"createdAt"`
	SentAt         string `json:"sentAt"`
}
