// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// FlowRuntime is the golang structure for table flow_runtime.
type FlowRuntime struct {
	Id              int64       `json:"id"                orm:"id"                description:""`
	TenantId        string      `json:"tenant_id"         orm:"tenant_id"         description:""`
	Enabled         bool        `json:"enabled"           orm:"enabled"           description:""`
	MaxActive       int         `json:"max_active"        orm:"max_active"        description:""`
	DefaultDueHours int         `json:"default_due_hours" orm:"default_due_hours" description:""`
	ReminderMinutes int         `json:"reminder_minutes"  orm:"reminder_minutes"  description:""`
	HistoryDays     int         `json:"history_days"      orm:"history_days"      description:""`
	TimeoutEnabled  bool        `json:"timeout_enabled"   orm:"timeout_enabled"   description:""`
	Revision        int         `json:"revision"          orm:"revision"          description:""`
	UpdatedBy       int64       `json:"updated_by"        orm:"updated_by"        description:"同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联"`
	UpdatedAt       *gtime.Time `json:"updated_at"        orm:"updated_at"        description:""`
}
