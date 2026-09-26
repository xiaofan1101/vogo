package sms

import "github.com/gogf/gf/v2/frame/g"

type TemplateListReq struct {
	Filters            string `json:"filters" v:"max-length:8192" dc:"额外筛选条件 JSON；仅接受对应列表支持的字段，条件之间为 AND"`
	Signature          string `json:"signature" v:"max-length:200"`
	ProviderTemplateId string `json:"providerTemplateId" v:"max-length:200"`
	CreatedFrom        string `json:"createdFrom" v:"max-length:40"`
	CreatedTo          string `json:"createdTo" v:"max-length:40"`

	g.Meta   `path:"/template/list" method:"get" tags:"通知中心-短信" summary:"获取短信模板列表"`
	Page     int    `json:"page" d:"1" v:"min:1"`
	PageSize int    `json:"pageSize" d:"10" v:"min:1|max:100"`
	Keyword  string `json:"keyword"`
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
	Id                 int64  `json:"id"`
	Code               string `json:"code" v:"required"`
	Name               string `json:"name" v:"required"`
	Content            string `json:"content" v:"required"`
	ProviderTemplateId string `json:"providerTemplateId"`
	Signature          string `json:"signature"`
	Status             int    `json:"status" d:"1" v:"in:1,2"`
	Remark             string `json:"remark"`
}

type TemplateSaveRes struct {
	Id int64 `json:"id,string"`
}

type TemplateDeleteReq struct {
	g.Meta `path:"/template/delete" method:"post" tags:"通知中心-短信" summary:"删除短信模板"`
	Ids    []int64 `json:"ids" v:"required"`
}

type TemplateDeleteRes struct{}

type TemplateStatusReq struct {
	g.Meta `path:"/template/status" method:"post" tags:"通知中心-短信" summary:"修改短信模板状态"`
	Ids    []int64 `json:"ids" v:"required"`
	Status int     `json:"status" v:"required|in:1,2"`
}

type TemplateStatusRes struct{}

type VariableListReq struct {
	Filters     string `json:"filters" v:"max-length:8192" dc:"额外筛选条件 JSON；仅接受对应列表支持的字段，条件之间为 AND"`
	Example     string `json:"example" v:"max-length:200"`
	CreatedFrom string `json:"createdFrom" v:"max-length:40"`
	CreatedTo   string `json:"createdTo" v:"max-length:40"`

	g.Meta   `path:"/variable/list" method:"get" tags:"通知中心-短信" summary:"获取短信变量列表"`
	Page     int    `json:"page" d:"1" v:"min:1"`
	PageSize int    `json:"pageSize" d:"20" v:"min:1|max:100"`
	Keyword  string `json:"keyword"`
	Status   int    `json:"status"`
}

type VariableItem struct {
	AuditInfo
	Id      int64  `json:"id,string"`
	Code    string `json:"code"`
	Name    string `json:"name"`
	Example string `json:"example"`
	Status  int    `json:"status"`
	Remark  string `json:"remark"`
}

type VariableListRes struct {
	Items []VariableItem `json:"items"`
	Total int            `json:"total"`
}

type VariableSaveReq struct {
	g.Meta  `path:"/variable/save" method:"post" tags:"通知中心-短信" summary:"创建或更新短信变量"`
	Id      int64  `json:"id"`
	Code    string `json:"code" v:"required"`
	Name    string `json:"name" v:"required"`
	Example string `json:"example"`
	Status  int    `json:"status" d:"1" v:"in:1,2"`
	Remark  string `json:"remark"`
}

type VariableSaveRes struct {
	Id int64 `json:"id,string"`
}

type VariableDeleteReq struct {
	g.Meta `path:"/variable/delete" method:"post" tags:"通知中心-短信" summary:"删除短信变量"`
	Ids    []int64 `json:"ids" v:"required"`
}

type VariableDeleteRes struct{}

type VariableStatusReq struct {
	g.Meta `path:"/variable/status" method:"post" tags:"通知中心-短信" summary:"修改短信变量状态"`
	Ids    []int64 `json:"ids" v:"required"`
	Status int     `json:"status" v:"required|in:1,2"`
}

type VariableStatusRes struct{}

type PreviewReq struct {
	g.Meta     `path:"/preview" method:"post" tags:"通知中心-短信" summary:"预览短信模板"`
	TemplateId int64             `json:"templateId" v:"required"`
	Variables  map[string]string `json:"variables"`
}

type PreviewRes struct {
	Content   string   `json:"content"`
	Variables []string `json:"variables"`
}

type SendReq struct {
	g.Meta     `path:"/send" method:"post" tags:"通知中心-短信" summary:"发送短信" transaction:"service"`
	TemplateId int64             `json:"templateId" v:"required"`
	RequestId  string            `json:"requestId" v:"required|regex:^[A-Za-z0-9_-]{16,64}$#短信发送幂等键不能为空|短信发送幂等键格式无效"`
	Phone      string            `json:"phone" v:"required"`
	Variables  map[string]string `json:"variables"`
}

type SendRes struct {
	LogId  int64  `json:"logId,string"`
	Status string `json:"status"`
}

type LogListReq struct {
	Filters     string `json:"filters" v:"max-length:8192" dc:"额外筛选条件 JSON；仅接受对应列表支持的字段，条件之间为 AND"`
	RequestId   string `json:"requestId" v:"max-length:200"`
	CreatedFrom string `json:"createdFrom" v:"max-length:40"`
	CreatedTo   string `json:"createdTo" v:"max-length:40"`

	g.Meta       `path:"/log/list" method:"get" tags:"通知中心-短信" summary:"获取短信发送日志"`
	Page         int    `json:"page" d:"1" v:"min:1"`
	PageSize     int    `json:"pageSize" d:"10" v:"min:1|max:100"`
	TemplateCode string `json:"templateCode"`
	Status       string `json:"status"`
	Phone        string `json:"phone"`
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
	Items []LogItem `json:"items"`
	Total int       `json:"total"`
}
