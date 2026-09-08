// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// NotificationDelivery is the golang structure of table notification_delivery for DAO operations like Where/Data.
type NotificationDelivery struct {
	g.Meta         `orm:"table:notification_delivery, do:true"`
	Id             any         //
	TenantId       any         //
	NoticeId       any         // 消息历史快照引用，可失联；发送前校验消息有效，删除消息取消排队
	UserId         any         // 历史收件用户；共享机器人目标使用0，每条通知每个共享渠道只发送一次
	Title          any         //
	UserName       any         //
	Channel        any         //
	ReceiverMasked any         // 收件地址脱敏快照，真实地址仅存于加密载荷
	Payload        *gjson.Json // 加密的接收地址、内容和短信模板变量快照；模板为可失联引用，发送时重新校验
	Status         any         // queued排队，sending发送中，sent已交供应商，failed明确失败，unknown结果待确认，cancelled取消
	Attempts       any         //
	LeaseUntil     *gtime.Time //
	SentAt         *gtime.Time //
	Error          any         //
	CreatedBy      any         // 操作人弱引用，允许系统0或人员清理后失联
	CreatedAt      *gtime.Time //
	UpdatedAt      *gtime.Time //
}
