package model

type SmsTemplateListInput struct {
	Filters            string
	Signature          string
	ProviderTemplateId string
	CreatedFrom        string
	CreatedTo          string

	Page     int
	PageSize int
	Keyword  string
	Status   int
}

type SmsTemplateItem struct {
	AuditInfo
	Id                 int64  `json:"id"`
	Code               string `json:"code"`
	Name               string `json:"name"`
	Content            string `json:"content"`
	ProviderTemplateId string `json:"provider_template_id"`
	Signature          string `json:"signature"`
	Status             int    `json:"status"`
	Remark             string `json:"remark"`
}

type SmsTemplateListOutput struct {
	Items []SmsTemplateItem
	Total int
}

type SmsTemplateSaveInput struct {
	Id                 int64
	Code               string
	Name               string
	Content            string
	ProviderTemplateId string
	Signature          string
	Status             int
	Remark             string
}

type SmsVariableListInput struct {
	Filters     string
	Example     string
	CreatedFrom string
	CreatedTo   string

	Page     int
	PageSize int
	Keyword  string
	Status   int
}

type SmsVariableItem struct {
	AuditInfo
	Id      int64  `json:"id"`
	Code    string `json:"code"`
	Name    string `json:"name"`
	Example string `json:"example"`
	Status  int    `json:"status"`
	Remark  string `json:"remark"`
}

type SmsVariableListOutput struct {
	Items []SmsVariableItem
	Total int
}

type SmsVariableSaveInput struct {
	Id      int64
	Code    string
	Name    string
	Example string
	Status  int
	Remark  string
}

type SmsPreviewInput struct {
	TemplateId int64
	Variables  map[string]string
}

type SmsPreviewOutput struct {
	Content   string
	Variables []string
}

type SmsSendInput struct {
	TemplateId int64
	RequestId  string
	Phone      string
	Variables  map[string]string
}

type SmsSendOutput struct {
	LogId  int64
	Status string
}

type SmsLogListInput struct {
	Filters     string
	RequestId   string
	CreatedFrom string
	CreatedTo   string

	Page         int
	PageSize     int
	TemplateCode string
	Status       string
	Phone        string
}

type SmsLogItem struct {
	Id                int64             `json:"id"`
	RequestId         string            `json:"request_id"`
	TemplateId        int64             `json:"template_id"`
	TemplateCode      string            `json:"template_code"`
	PhoneMasked       string            `json:"phone_masked"`
	TemplateSnapshot  string            `json:"template_snapshot"`
	Variables         map[string]string `json:"variables"`
	Provider          string            `json:"provider"`
	ProviderMessageId string            `json:"provider_message_id"`
	Status            string            `json:"status"`
	Error             string            `json:"error"`
	SentAt            string            `json:"sent_at"`
	CreatedAt         string            `json:"created_at"`
}

type SmsLogListOutput struct {
	Items []SmsLogItem
	Total int
}
