package sms

import "github.com/gogf/gf/v2/frame/g"

type TemplateListReq struct {
	Filters            string `json:"filters" v:"max-length:8192#common.filters_too_long" dc:"额外筛选条件 JSON；仅接受对应列表支持的字段，条件之间为 AND"`
	SortBy             string `json:"sortBy" v:"max-length:64#list_filter.order_invalid"`
	SortDirection      string `json:"sortDirection" v:"max-length:4#list_filter.order_invalid"`
	Signature          string `json:"signature" v:"max-length:200#sms.signature_filter_too_long"`
	ProviderTemplateId string `json:"providerTemplateId" v:"max-length:200#sms.provider_template_id_filter_too_long"`
	CreatedFrom        string `json:"createdFrom" v:"max-length:40#common.created_from_invalid"`
	CreatedTo          string `json:"createdTo" v:"max-length:40#common.created_to_invalid"`

	g.Meta   `path:"/template/list" method:"get" tags:"通知中心-短信" summary:"获取短信模板列表"`
	Page     int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize int    `json:"pageSize" d:"10" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
	Keyword  string `json:"keyword" v:"max-length:100#common.keyword_too_long"`
	Status   int    `json:"status"`
}

type TemplateItem struct {
	AuditInfo
	Id                 int64  `json:"id,string"`
	Code               string `json:"code"`
	Name               string `json:"name"`
	Content            string `json:"content"`
	ProviderTemplateId string `json:"providerTemplateId"`
	Signature          string `json:"signature"`
	Status             int    `json:"status"`
	Remark             string `json:"remark"`
}

type TemplateListRes struct {
	Items []TemplateItem `json:"items"`
	Total int            `json:"total"`
}

type TemplateSaveReq struct {
	g.Meta             `path:"/template/save" method:"post" tags:"通知中心-短信" summary:"创建或更新短信模板"`
	Id                 int64  `json:"id" v:"min:0#sms.template_id_invalid"`
	Code               string `json:"code" v:"required|max-length:64#sms.template_code_required|sms.template_code_too_long"`
	Name               string `json:"name" v:"required|max-length:128#sms.template_name_required|sms.template_name_too_long"`
	Content            string `json:"content" v:"required|max-length:1000#sms.template_content_required|sms.template_content_too_long"`
	ProviderTemplateId string `json:"providerTemplateId" v:"max-length:128#sms.provider_template_id_too_long"`
	Signature          string `json:"signature" v:"max-length:64#sms.signature_too_long"`
	Status             int    `json:"status" d:"1" v:"in:1,2#sms.template_status_invalid"`
	Remark             string `json:"remark" v:"max-length:500#common.remark_too_long"`
}

type TemplateSaveRes struct {
	Id int64 `json:"id,string"`
}

type TemplateDeleteReq struct {
	g.Meta `path:"/template/delete" method:"post" tags:"通知中心-短信" summary:"删除短信模板"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#sms.delete_ids_required|common.batch_limit"`
}

type TemplateDeleteRes struct{}

type TemplateStatusReq struct {
	g.Meta `path:"/template/status" method:"post" tags:"通知中心-短信" summary:"修改短信模板状态"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#sms.template_ids_required|common.batch_limit"`
	Status int     `json:"status" v:"required|in:1,2#common.status_required|common.status_invalid"`
}

type TemplateStatusRes struct{}

type PreviewReq struct {
	g.Meta     `path:"/preview" method:"post" tags:"通知中心-短信" summary:"预览短信模板"`
	TemplateId int64             `json:"templateId" v:"required#sms.template_required"`
	Variables  map[string]string `json:"variables" v:"max-length:20#sms.variables_too_many"`
}

type PreviewRes struct {
	Content   string   `json:"content"`
	Variables []string `json:"variables"`
}

type SendReq struct {
	g.Meta     `path:"/send" method:"post" tags:"通知中心-短信" summary:"发送短信" transaction:"service"`
	TemplateId int64             `json:"templateId" v:"required#sms.template_required"`
	RequestId  string            `json:"requestId" v:"required|max-length:64|regex:^[A-Za-z0-9_-]{16,64}$#sms.request_id_required|sms.request_id_invalid|sms.request_id_invalid"`
	Phone      string            `json:"phone" v:"required|max-length:32#sms.phone_required|sms.phone_too_long"`
	Variables  map[string]string `json:"variables" v:"max-length:20#sms.variables_too_many"`
}

type SendRes struct {
	LogId  int64  `json:"logId,string"`
	Status string `json:"status"`
}

type LogListReq struct {
	Filters       string `json:"filters" v:"max-length:8192#common.filters_too_long" dc:"额外筛选条件 JSON；仅接受对应列表支持的字段，条件之间为 AND"`
	SortBy        string `json:"sortBy" v:"max-length:64#list_filter.order_invalid"`
	SortDirection string `json:"sortDirection" v:"max-length:4#list_filter.order_invalid"`
	RequestId     string `json:"requestId" v:"max-length:200#sms.request_id_filter_too_long"`
	CreatedFrom   string `json:"createdFrom" v:"max-length:40#common.created_from_invalid"`
	CreatedTo     string `json:"createdTo" v:"max-length:40#common.created_to_invalid"`

	g.Meta       `path:"/log/list" method:"get" tags:"通知中心-短信" summary:"获取短信发送日志"`
	Page         int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize     int    `json:"pageSize" d:"10" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
	TemplateCode string `json:"templateCode" v:"max-length:64#sms.template_code_too_long"`
	Status       string `json:"status" v:"max-length:16#sms.log_status_too_long"`
	Phone        string `json:"phone" v:"max-length:32#sms.phone_too_long"`
	ExactTotal   bool   `json:"exactTotal" dc:"为 true 时总数数全（最多 10 秒，数不完仍返回 totalCapped）：页面拿到 totalCapped 后用同样的条件再请求一次，显示真实总数"`
}

type LogItem struct {
	Id                int64             `json:"id,string"`
	RequestId         string            `json:"requestId"`
	TemplateId        int64             `json:"templateId,string"`
	TemplateCode      string            `json:"templateCode"`
	PhoneMasked       string            `json:"phoneMasked"`
	TemplateSnapshot  string            `json:"templateSnapshot"`
	Variables         map[string]string `json:"variables"`
	Provider          string            `json:"provider"`
	ProviderMessageId string            `json:"providerMessageId"`
	Status            string            `json:"status"`
	Error             string            `json:"error"`
	SentAt            string            `json:"sentAt"`
	CreatedAt         string            `json:"createdAt"`
}

type LogListRes struct {
	Items       []LogItem `json:"items"`
	Total       int       `json:"total"`
	TotalCapped bool      `json:"totalCapped" dc:"总数超过 10000 条时为 true：total 停在 10000，只能翻看前 10000 条"`
}
