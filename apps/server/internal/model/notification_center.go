package model

type NoticeDeliverySettings struct {
	Channels      []string          `json:"channels"`
	SMSTemplateId int64             `json:"smsTemplateId,string"`
	SMSVariables  map[string]string `json:"smsVariables"`
}

type NotificationChannelInput struct {
	Channel     string
	Status      int
	Host        string
	Port        int
	Username    string
	Password    string
	From        string
	TLSMode     string
	Endpoint    string
	Token       string
	Secret      string
	ChatID      string
	TargetName  string
	ClearSecret bool
}

type NotificationChannelItem struct {
	Channel          string
	Status           int
	Host             string
	Port             int
	Username         string
	From             string
	TLSMode          string
	Endpoint         string
	HasSecret        bool
	HasEndpoint      bool
	HasSigningSecret bool
	ChatID           string
	TargetName       string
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

type NotificationMessageTemplate struct {
	Id        int64
	Code      string
	Name      string
	Title     string
	Content   string
	Channels  []string
	Variables []string
	Status    int
	Remark    string
	UpdatedAt string
}

type NotificationChannelOption struct {
	Channel    string
	Status     int
	TargetName string
}
