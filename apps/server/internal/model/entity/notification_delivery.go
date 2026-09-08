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
	UserId         int64       `json:"user_id"         orm:"user_id"         description:"历史收件用户；共享机器人目标使用0，每条通知每个共享渠道只发送一次"`
	Title          string      `json:"title"           orm:"title"           description:""`
	UserName       string      `json:"user_name"       orm:"user_name"       description:""`
	Channel        string      `json:"channel"         orm:"channel"         description:""`
	ReceiverMasked string      `json:"receiver_masked" orm:"receiver_masked" description:"收件地址脱敏快照，真实地址仅存于加密载荷"`
	Payload        *gjson.Json `json:"payload"         orm:"payload"         description:"加密的接收地址、内容和短信模板变量快照；模板为可失联引用，发送时重新校验"`
	Status         string      `json:"status"          orm:"status"          description:"queued排队，sending发送中，sent已交供应商，failed明确失败，unknown结果待确认，cancelled取消"`
	Attempts       int         `json:"attempts"        orm:"attempts"        description:""`
	LeaseUntil     *gtime.Time `json:"lease_until"     orm:"lease_until"     description:""`
	SentAt         *gtime.Time `json:"sent_at"         orm:"sent_at"         description:""`
	Error          string      `json:"error"           orm:"error"           description:""`
	CreatedBy      int64       `json:"created_by"      orm:"created_by"      description:"操作人弱引用，允许系统0或人员清理后失联"`
	CreatedAt      *gtime.Time `json:"created_at"      orm:"created_at"      description:""`
	UpdatedAt      *gtime.Time `json:"updated_at"      orm:"updated_at"      description:""`
}
