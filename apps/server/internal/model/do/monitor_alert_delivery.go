// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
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
	ScheduledAt        *gtime.Time //
	SentAt             *gtime.Time //
	Error              any         //
	CreatedAt          *gtime.Time //
	UpdatedAt          *gtime.Time //
}
