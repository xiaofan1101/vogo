// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"
)

// SmsSendLog is the golang structure for table sms_send_log.
type SmsSendLog struct {
	Id                int64       `json:"id"                  orm:"id"                  description:""`
	TenantId          string      `json:"tenant_id"           orm:"tenant_id"           description:""`
	RequestId         string      `json:"request_id"          orm:"request_id"          description:""`
	TemplateId        int64       `json:"template_id"         orm:"template_id"         description:""`
	TemplateCode      string      `json:"template_code"       orm:"template_code"       description:""`
	PhoneMasked       string      `json:"phone_masked"        orm:"phone_masked"        description:""`
	PhoneHash         string      `json:"phone_hash"          orm:"phone_hash"          description:""`
	TemplateSnapshot  string      `json:"template_snapshot"   orm:"template_snapshot"   description:""`
	Variables         *gjson.Json `json:"variables"           orm:"variables"           description:""`
	Provider          string      `json:"provider"            orm:"provider"            description:""`
	ProviderMessageId string      `json:"provider_message_id" orm:"provider_message_id" description:""`
	Status            string      `json:"status"              orm:"status"              description:""`
	Error             string      `json:"error"               orm:"error"               description:""`
	TextParams        *gjson.Json `json:"text_params"         orm:"text_params"         description:"error 的参数：失败原因存翻译编码，读出时按查看人的语言渲染"`
	SentAt            *gtime.Time `json:"sent_at"             orm:"sent_at"             description:""`
	FinishedAt        *gtime.Time `json:"finished_at"         orm:"finished_at"         description:"发送有结果（成功、失败或结果未知）的时间；为空表示还在排队或发送中。日志外发按它推进进度"`
	CreatedBy         int64       `json:"created_by"          orm:"created_by"          description:""`
	CreatedAt         *gtime.Time `json:"created_at"          orm:"created_at"          description:""`
}
