package v1

import (
	systemapi "vogo/api/admin/system"
)

// Item 通知公告项
type Item struct {
	SourceKind       string           `json:"sourceKind"`
	DeliverySettings DeliverySettings `json:"deliverySettings"`
	systemapi.AuditInfo
	Id         int64    `json:"id,string"`
	Title      string   `json:"title"`
	Content    string   `json:"content"`
	Type       int      `json:"type"`
	TargetType string   `json:"targetType"`
	TargetIds  []string `json:"targetIds"`
	Status     int      `json:"status"`
	Remark     string   `json:"remark"`

	PublishedAt    string         `json:"publishedAt" dc:"首次发布时间，草稿为空"`
	RecipientCount int            `json:"recipientCount" dc:"站内接收人数，发布后才有"`
	ReadCount      int            `json:"readCount" dc:"已读人数"`
	DeliveryCounts map[string]int `json:"deliveryCounts" dc:"外部渠道各投递状态的条数，键是 queued、sending、sent、failed、unknown、cancelled；没有「查看投递记录」权限时为 null"`
}

// The inbox is always retained; external channels are optional additions.
type DeliverySettings struct {
	Channels      []string          `json:"channels"`
	SMSTemplateId int64             `json:"smsTemplateId,string"`
	SMSVariables  map[string]string `json:"smsVariables"`
}

type DeliverySettingsInput struct {
	Channels      []string          `json:"channels" v:"max-length:9|foreach|max-length:16#notice.channels_invalid||notice.channels_invalid" dc:"可选 inbox、email、sms、feishu、lark、wecom、dingtalk、telegram、webhook，服务层拒绝无效或重复渠道，最多9项"`
	SMSTemplateId int64             `json:"smsTemplateId" v:"min:0#notice.sms_template_invalid" dc:"仅选择 sms 渠道时保存"`
	SMSVariables  map[string]string `json:"smsVariables" v:"max-length:20#notice.sms_variables_too_many" dc:"仅选择 sms 渠道时保存；服务层限制最多20个变量，变量名最长64个字符，变量值最长512个字符"`
}

type Fields struct {
	DeliverySettings *DeliverySettingsInput `json:"deliverySettings"`

	Title      string  `json:"title" v:"required|max-length:128#notice.title_required|notice.title_too_long"`
	Content    string  `json:"content" v:"required|max-length:20000#notice.content_required|notice.content_too_long"`
	Type       int     `json:"type" d:"1" v:"in:1,2#notice.type_invalid"`
	TargetType string  `json:"targetType" d:"all" v:"in:all,users,depts,roles#notice.target_type_invalid"`
	TargetIds  []int64 `json:"targetIds" v:"max-length:500#notice.targets_too_many" dc:"接收范围为 users、depts、roles 时的用户、部门或角色ID，最多500项；部门包含全部下级部门；接收范围为 all 时忽略"`
	Remark     string  `json:"remark" v:"max-length:500#common.remark_too_long"`
}
