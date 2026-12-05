// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"
)

// JobAlertEvent is the golang structure for table job_alert_event.
type JobAlertEvent struct {
	Id           int64       `json:"id"            orm:"id"            description:""`
	TenantId     string      `json:"tenant_id"     orm:"tenant_id"     description:""`
	RuleId       int64       `json:"rule_id"       orm:"rule_id"       description:""`
	JobId        int64       `json:"job_id"        orm:"job_id"        description:""`
	ExecutionId  int64       `json:"execution_id"  orm:"execution_id"  description:""`
	EventType    string      `json:"event_type"    orm:"event_type"    description:""`
	Channel      string      `json:"channel"       orm:"channel"       description:""`
	Receiver     string      `json:"receiver"      orm:"receiver"      description:""`
	DedupeKey    string      `json:"dedupe_key"    orm:"dedupe_key"    description:""`
	Status       string      `json:"status"        orm:"status"        description:""`
	Payload      *gjson.Json `json:"payload"       orm:"payload"       description:""`
	RetryCount   int         `json:"retry_count"   orm:"retry_count"   description:""`
	ScheduledAt  *gtime.Time `json:"scheduled_at"  orm:"scheduled_at"  description:""`
	SentAt       *gtime.Time `json:"sent_at"       orm:"sent_at"       description:""`
	ErrorMessage string      `json:"error_message" orm:"error_message" description:""`
	TextParams   *gjson.Json `json:"text_params"   orm:"text_params"   description:"error_message 的参数：系统写的原因和失败原因存翻译编码，读出时按查看人的语言渲染"`
	CreatedBy    int64       `json:"created_by"    orm:"created_by"    description:""`
	UpdatedBy    int64       `json:"updated_by"    orm:"updated_by"    description:""`
	DeletedBy    int64       `json:"deleted_by"    orm:"deleted_by"    description:""`
	CreatedAt    *gtime.Time `json:"created_at"    orm:"created_at"    description:""`
	UpdatedAt    *gtime.Time `json:"updated_at"    orm:"updated_at"    description:""`
	DeletedAt    *gtime.Time `json:"deleted_at"    orm:"deleted_at"    description:""`
}
