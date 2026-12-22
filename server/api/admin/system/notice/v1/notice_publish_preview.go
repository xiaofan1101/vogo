package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// PublishPreviewReq 发布前预览的条件：传 id 时，没传的项取已保存的公告
type PublishPreviewReq struct {
	g.Meta           `path:"/publish-preview" method:"post" tags:"通知中心-发布通知" summary:"预览发布通知公告的接收人数和发送量"`
	Id               int64                  `json:"id" v:"min:0#common.id_required" dc:"已保存的公告ID，新增时不传"`
	TargetType       string                 `json:"targetType" v:"in:all,users,depts,roles#notice.target_type_invalid"`
	TargetIds        []int64                `json:"targetIds" v:"max-length:500#notice.targets_too_many"`
	DeliverySettings *DeliverySettingsInput `json:"deliverySettings"`
}

// PublishPreviewRes 发布预览
type PublishPreviewRes struct {
	SendPreview
}

// SendPreview 发布或补发会产生的发送量
type SendPreview struct {
	RecipientCount int                  `json:"recipientCount" dc:"站内接收人数"`
	Channels       []ChannelSendPreview `json:"channels" dc:"各外部渠道的发送量"`
}

// ChannelSendPreview 一个外部渠道的发送量
type ChannelSendPreview struct {
	Channel          string   `json:"channel"`
	SendCount        int      `json:"sendCount" dc:"会发出的条数"`
	UnreachableCount int      `json:"unreachableCount" dc:"没有可用邮箱或手机号、发不了的人数"`
	SkippedCount     int      `json:"skippedCount" dc:"仅补发：已发送、发送中、排队中和结果待确认，不再发送的条数"`
	Targets          []string `json:"targets" dc:"会发到的群或 Webhook 名称"`
}
