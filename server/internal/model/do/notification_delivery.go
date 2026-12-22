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
	UserId         any         // 历史收件用户；发到群或 Webhook 时为0，每条通知每个目的地只发送一次
	Title          any         //
	UserName       any         //
	Channel        any         //
	ReceiverMasked any         // 收件地址脱敏快照，真实地址仅存于加密载荷
	TargetKey      any         // 机器人渠道的目的地标识（群机器人地址、群或私信的人），不含地址和密钥；发送时配置里已没有这个目的地就取消。其他渠道为空
	Payload        *gjson.Json // 加密的接收地址、内容和短信模板变量快照；模板为可失联引用，发送时重新校验
	Status         any         // queued排队，sending发送中，sent已交供应商，failed明确失败，unknown结果待确认，cancelled取消
	Attempts       any         //
	ScheduledAt    *gtime.Time // 最早发送时间；机器人被限速时往后推，不计入发送次数
	LeaseUntil     *gtime.Time //
	SentAt         *gtime.Time //
	Error          any         //
	TextParams     *gjson.Json // error 的参数：失败原因存翻译编码，读出时按查看人的语言渲染
	CreatedBy      any         // 操作人弱引用，允许系统0或人员清理后失联
	CreatedAt      *gtime.Time //
	UpdatedAt      *gtime.Time //
}
