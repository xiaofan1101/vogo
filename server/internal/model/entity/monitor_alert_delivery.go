// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/encoding/gjson"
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
	Retryable          bool        `json:"retryable"           orm:"retryable"           description:"失败后还会不会自动重试：再发也一样会失败的（如接收方要求跳转）为 false，人工重试时恢复为 true"`
	ScheduledAt        *gtime.Time `json:"scheduled_at"        orm:"scheduled_at"        description:""`
	SentAt             *gtime.Time `json:"sent_at"             orm:"sent_at"             description:""`
	Error              string      `json:"error"               orm:"error"               description:""`
	TextParams         *gjson.Json `json:"text_params"         orm:"text_params"         description:"error 的参数：系统写的原因和失败原因存翻译编码，读出时按查看人的语言渲染"`
	CreatedAt          *gtime.Time `json:"created_at"          orm:"created_at"          description:""`
	UpdatedAt          *gtime.Time `json:"updated_at"          orm:"updated_at"          description:""`
	Kind               string      `json:"kind"                orm:"kind"                description:"通知内容：firing 告警，resolved 恢复"`
}
