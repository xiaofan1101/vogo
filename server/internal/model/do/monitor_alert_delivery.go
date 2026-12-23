// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// MonitorAlertDelivery is the golang structure of table monitor_alert_delivery for DAO operations like Where/Data.
type MonitorAlertDelivery struct {
	g.Meta             `orm:"table:monitor_alert_delivery, do:true"`
	Id                 any         //
	TenantId           any         //
	IncidentId         any         //
	Channel            any         //
	ReceiverCiphertext any         //
	ReceiverMasked     any         //
	Status             any         //
	RetryCount         any         //
	Retryable          any         // 失败后还会不会自动重试：再发也一样会失败的（如接收方要求跳转）为 false，人工重试时恢复为 true
	ScheduledAt        *gtime.Time //
	SentAt             *gtime.Time //
	Error              any         //
	TextParams         *gjson.Json // error 的参数：系统写的原因和失败原因存翻译编码，读出时按查看人的语言渲染
	CreatedAt          *gtime.Time //
	UpdatedAt          *gtime.Time //
	Kind               any         // 通知内容：firing 告警，resolved 恢复
}
