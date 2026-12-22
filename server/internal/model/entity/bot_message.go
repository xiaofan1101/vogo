// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"
)

// BotMessage is the golang structure for table bot_message.
type BotMessage struct {
	Id           int64       `json:"id"            orm:"id"            description:""`
	TenantId     string      `json:"tenant_id"     orm:"tenant_id"     description:""`
	SourceKind   string      `json:"source_kind"   orm:"source_kind"   description:"来源模块，如 flow"`
	SourceKey    string      `json:"source_key"    orm:"source_key"    description:"来源模块里这次事件的标识；同一事件对同一目的地只入队一次"`
	ConfigOwner  string      `json:"config_owner"  orm:"config_owner"  description:"机器人配置归哪个模块，发送时按它和 config_id 读配置"`
	ConfigId     int64       `json:"config_id"     orm:"config_id"     description:""`
	Platform     string      `json:"platform"      orm:"platform"      description:""`
	TargetKind   string      `json:"target_kind"   orm:"target_kind"   description:""`
	TargetKey    string      `json:"target_key"    orm:"target_key"    description:"目的地标识，不含地址和密钥；发送时配置里已没有这个目的地就取消，不会改发到别处"`
	ReceiverName string      `json:"receiver_name" orm:"receiver_name" description:"入队时的群名或收信人姓名，只用于显示"`
	Title        string      `json:"title"         orm:"title"         description:""`
	Payload      *gjson.Json `json:"payload"       orm:"payload"       description:"加密的消息内容和收信人编号，不含机器人密钥"`
	Status       string      `json:"status"        orm:"status"        description:"queued排队，sending发送中，sent平台已接收，failed失败，cancelled取消"`
	Attempts     int         `json:"attempts"      orm:"attempts"      description:""`
	ScheduledAt  *gtime.Time `json:"scheduled_at"  orm:"scheduled_at"  description:"最早发送时间；被限速时往后推，不计入发送次数"`
	LeaseUntil   *gtime.Time `json:"lease_until"   orm:"lease_until"   description:""`
	SentAt       *gtime.Time `json:"sent_at"       orm:"sent_at"       description:""`
	Error        string      `json:"error"         orm:"error"         description:""`
	TextParams   *gjson.Json `json:"text_params"   orm:"text_params"   description:"error 的参数：失败原因存翻译编码，读出时按查看人的语言渲染"`
	CreatedBy    int64       `json:"created_by"    orm:"created_by"    description:""`
	CreatedAt    *gtime.Time `json:"created_at"    orm:"created_at"    description:""`
	UpdatedAt    *gtime.Time `json:"updated_at"    orm:"updated_at"    description:""`
}
