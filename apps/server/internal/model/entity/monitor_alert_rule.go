// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"
)

// MonitorAlertRule is the golang structure for table monitor_alert_rule.
type MonitorAlertRule struct {
	Id              int64       `json:"id"                orm:"id"                description:""`
	TenantId        string      `json:"tenant_id"         orm:"tenant_id"         description:""`
	Name            string      `json:"name"              orm:"name"              description:""`
	Metric          string      `json:"metric"            orm:"metric"            description:""`
	Comparator      string      `json:"comparator"        orm:"comparator"        description:""`
	Threshold       float64     `json:"threshold"         orm:"threshold"         description:""`
	WindowMinutes   int         `json:"window_minutes"    orm:"window_minutes"    description:""`
	ConsecutiveHits int         `json:"consecutive_hits"  orm:"consecutive_hits"  description:""`
	CooldownSeconds int         `json:"cooldown_seconds"  orm:"cooldown_seconds"  description:""`
	Channels        *gjson.Json `json:"channels"          orm:"channels"          description:""`
	Receivers       *gjson.Json `json:"receivers"         orm:"receivers"         description:""`
	SilencedUntil   *gtime.Time `json:"silenced_until"    orm:"silenced_until"    description:""`
	Status          int         `json:"status"            orm:"status"            description:""`
	Sort            int         `json:"sort"              orm:"sort"              description:""`
	Remark          string      `json:"remark"            orm:"remark"            description:""`
	CreatedBy       int64       `json:"created_by"        orm:"created_by"        description:""`
	UpdatedBy       int64       `json:"updated_by"        orm:"updated_by"        description:""`
	DeletedBy       int64       `json:"deleted_by"        orm:"deleted_by"        description:""`
	CreatedAt       *gtime.Time `json:"created_at"        orm:"created_at"        description:""`
	UpdatedAt       *gtime.Time `json:"updated_at"        orm:"updated_at"        description:""`
	DeletedAt       *gtime.Time `json:"deleted_at"        orm:"deleted_at"        description:""`
	CurrentHits     int         `json:"current_hits"      orm:"current_hits"      description:""`
	LastEvaluatedAt *gtime.Time `json:"last_evaluated_at" orm:"last_evaluated_at" description:""`
	LastNotifiedAt  *gtime.Time `json:"last_notified_at"  orm:"last_notified_at"  description:""`
}
