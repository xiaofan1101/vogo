// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// BotMessage is the golang structure of table bot_message for DAO operations like Where/Data.
type BotMessage struct {
	g.Meta       `orm:"table:bot_message, do:true"`
	Id           any         //
	TenantId     any         //
	SourceKind   any         // 来源模块，如 flow
	SourceKey    any         // 来源模块里这次事件的标识；同一事件对同一目的地只入队一次
	ConfigOwner  any         // 机器人配置归哪个模块，发送时按它和 config_id 读配置
	ConfigId     any         //
	Platform     any         //
	TargetKind   any         //
	TargetKey    any         // 目的地标识，不含地址和密钥；发送时配置里已没有这个目的地就取消，不会改发到别处
	ReceiverName any         // 入队时的群名或收信人姓名，只用于显示
	Title        any         //
	Payload      *gjson.Json // 加密的消息内容和收信人编号，不含机器人密钥
	Status       any         // queued排队，sending发送中，sent平台已接收，failed失败，cancelled取消
	Attempts     any         //
	ScheduledAt  *gtime.Time // 最早发送时间；被限速时往后推，不计入发送次数
	LeaseUntil   *gtime.Time //
	SentAt       *gtime.Time //
	Error        any         //
	TextParams   *gjson.Json // error 的参数：失败原因存翻译编码，读出时按查看人的语言渲染
	CreatedBy    any         //
	CreatedAt    *gtime.Time //
	UpdatedAt    *gtime.Time //
}
