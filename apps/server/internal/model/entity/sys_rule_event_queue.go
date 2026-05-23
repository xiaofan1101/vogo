// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"
)

// SysRuleEventQueue is the golang structure for table sys_rule_event_queue.
type SysRuleEventQueue struct {
	Id          int64       `json:"id"           orm:"id"           description:""`
	TenantId    string      `json:"tenant_id"    orm:"tenant_id"    description:""`
	EventType   string      `json:"event_type"   orm:"event_type"   description:""`
	Payload     *gjson.Json `json:"payload"      orm:"payload"      description:""`
	Status      string      `json:"status"       orm:"status"       description:""`
	RetryCount  int         `json:"retry_count"  orm:"retry_count"  description:""`
	Error       string      `json:"error"        orm:"error"        description:""`
	ScheduledAt *gtime.Time `json:"scheduled_at" orm:"scheduled_at" description:""`
	ProcessedAt *gtime.Time `json:"processed_at" orm:"processed_at" description:""`
	CreatedAt   *gtime.Time `json:"created_at"   orm:"created_at"   description:""`
	UpdatedAt   *gtime.Time `json:"updated_at"   orm:"updated_at"   description:""`
}
