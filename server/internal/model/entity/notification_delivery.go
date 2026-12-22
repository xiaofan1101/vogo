// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"
)

// NotificationDelivery is the golang structure for table notification_delivery.
type NotificationDelivery struct {
	Id             int64       `json:"id"              orm:"id"              description:""`
	TenantId       string      `json:"tenant_id"       orm:"tenant_id"       description:""`
	NoticeId       int64       `json:"notice_id"       orm:"notice_id"       description:"消息历史快照引用，可失联；发送前校验消息有效，删除消息取消排队"`
	UserId         int64       `json:"user_id"         orm:"user_id"         description:"历史收件用户；发到群或 Webhook 时为0，每条通知每个目的地只发送一次"`
	Title          string      `json:"title"           orm:"title"           description:""`
	UserName       string      `json:"user_name"       orm:"user_name"       description:""`
	Channel        string      `json:"channel"         orm:"channel"         description:""`
	ReceiverMasked string      `json:"receiver_masked" orm:"receiver_masked" description:"收件地址脱敏快照，真实地址仅存于加密载荷"`
	TargetKey      string      `json:"target_key"      orm:"target_key"      description:"机器人渠道的目的地标识（群机器人地址、群或私信的人），不含地址和密钥；发送时配置里已没有这个目的地就取消。其他渠道为空"`
	Payload        *gjson.Json `json:"payload"         orm:"payload"         description:"加密的接收地址、内容和短信模板变量快照；模板为可失联引用，发送时重新校验"`
	Status         string      `json:"status"          orm:"status"          description:"queued排队，sending发送中，sent已交供应商，failed明确失败，unknown结果待确认，cancelled取消"`
	Attempts       int         `json:"attempts"        orm:"attempts"        description:""`
	ScheduledAt    *gtime.Time `json:"scheduled_at"    orm:"scheduled_at"    description:"最早发送时间；机器人被限速时往后推，不计入发送次数"`
	LeaseUntil     *gtime.Time `json:"lease_until"     orm:"lease_until"     description:""`
	SentAt         *gtime.Time `json:"sent_at"         orm:"sent_at"         description:""`
	Error          string      `json:"error"           orm:"error"           description:""`
	TextParams     *gjson.Json `json:"text_params"     orm:"text_params"     description:"error 的参数：失败原因存翻译编码，读出时按查看人的语言渲染"`
	CreatedBy      int64       `json:"created_by"      orm:"created_by"      description:"操作人弱引用，允许系统0或人员清理后失联"`
	CreatedAt      *gtime.Time `json:"created_at"      orm:"created_at"      description:""`
	UpdatedAt      *gtime.Time `json:"updated_at"      orm:"updated_at"      description:""`
}
