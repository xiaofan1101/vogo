package model

type NoticeDeliverySettings struct {
	Channels      []string          `json:"channels"`
	SMSTemplateId int64             `json:"smsTemplateId,string"`
	SMSVariables  map[string]string `json:"smsVariables"`
}

type NotificationChannelInput struct {
	Channel  string
	Status   int
	Host     string
	Port     int
	Username string
	Password string
	From     string
	TLSMode  string
	Endpoint string
	Token    string
}

type NotificationChannelItem struct {
	Channel   string
	Status    int
	Host      string
	Port      int
	Username  string
	From      string
	TLSMode   string
	Endpoint  string
	HasSecret bool
}

type NotificationDeliveryInput struct {
	Page        int
	PageSize    int
	Keyword     string
	Channel     string
	Status      string
	CreatedFrom string
	CreatedTo   string
	NoticeId    int64
}

type NotificationDeliveryItem struct {
	Id             int64
	NoticeId       int64
	Title          string
	UserName       string
	ReceiverMasked string
	Channel        string
	Status         string
	Attempts       int
	Error          string
	CreatedAt      string
	SentAt         string
}

type NotificationTemplateItem struct {
	Id        int64
	Name      string
	Content   string
	Variables []string
}
