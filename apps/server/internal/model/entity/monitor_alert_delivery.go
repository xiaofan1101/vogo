// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// MonitorAlertDelivery is the golang structure for table monitor_alert_delivery.
type MonitorAlertDelivery struct {
	Id                 int64       `json:"id"                  orm:"id"                  description:""`
	TenantId           string      `json:"tenant_id"           orm:"tenant_id"           description:""`
	IncidentId         int64       `json:"incident_id"         orm:"incident_id"         description:""`
	Channel            string      `json:"channel"             orm:"channel"             description:""`
	ReceiverCiphertext string      `json:"receiver_ciphertext" orm:"receiver_ciphertext" description:""`
	ReceiverMasked     string      `json:"receiver_masked"     orm:"receiver_masked"     description:""`
	Status             string      `json:"status"              orm:"status"              description:""`
	RetryCount         int         `json:"retry_count"         orm:"retry_count"         description:""`
	ScheduledAt        *gtime.Time `json:"scheduled_at"        orm:"scheduled_at"        description:""`
	SentAt             *gtime.Time `json:"sent_at"             orm:"sent_at"             description:""`
	Error              string      `json:"error"               orm:"error"               description:""`
	CreatedAt          *gtime.Time `json:"created_at"          orm:"created_at"          description:""`
	UpdatedAt          *gtime.Time `json:"updated_at"          orm:"updated_at"          description:""`
}
