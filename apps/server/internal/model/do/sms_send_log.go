// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// SmsSendLog is the golang structure of table sms_send_log for DAO operations like Where/Data.
type SmsSendLog struct {
	g.Meta            `orm:"table:sms_send_log, do:true"`
	Id                any         //
	TenantId          any         //
	RequestId         any         //
	TemplateId        any         //
	TemplateCode      any         //
	PhoneMasked       any         //
	PhoneHash         any         //
	TemplateSnapshot  any         //
	Variables         *gjson.Json //
	Provider          any         //
	ProviderMessageId any         //
	Status            any         //
	Error             any         //
	TextParams        *gjson.Json // error 的参数：失败原因存翻译编码，读出时按查看人的语言渲染
	SentAt            *gtime.Time //
	FinishedAt        *gtime.Time // 发送有结果（成功、失败或结果未知）的时间；为空表示还在排队或发送中。日志外发按它推进进度
	CreatedBy         any         //
	CreatedAt         *gtime.Time //
}
