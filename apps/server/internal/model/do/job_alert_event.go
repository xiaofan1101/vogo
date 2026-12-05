// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// JobAlertEvent is the golang structure of table job_alert_event for DAO operations like Where/Data.
type JobAlertEvent struct {
	g.Meta       `orm:"table:job_alert_event, do:true"`
	Id           any         //
	TenantId     any         //
	RuleId       any         //
	JobId        any         //
	ExecutionId  any         //
	EventType    any         //
	Channel      any         //
	Receiver     any         //
	DedupeKey    any         //
	Status       any         //
	Payload      *gjson.Json //
	RetryCount   any         //
	ScheduledAt  *gtime.Time //
	SentAt       *gtime.Time //
	ErrorMessage any         //
	TextParams   *gjson.Json // error_message 的参数：系统写的原因和失败原因存翻译编码，读出时按查看人的语言渲染
	CreatedBy    any         //
	UpdatedBy    any         //
	DeletedBy    any         //
	CreatedAt    *gtime.Time //
	UpdatedAt    *gtime.Time //
	DeletedAt    *gtime.Time //
}
