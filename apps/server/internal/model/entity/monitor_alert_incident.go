// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"
)

// MonitorAlertIncident is the golang structure for table monitor_alert_incident.
type MonitorAlertIncident struct {
	Id              int64       `json:"id"               orm:"id"               description:""`
	TenantId        string      `json:"tenant_id"        orm:"tenant_id"        description:""`
	RuleId          int64       `json:"rule_id"          orm:"rule_id"          description:""`
	DedupeKey       string      `json:"dedupe_key"       orm:"dedupe_key"       description:""`
	Metric          string      `json:"metric"           orm:"metric"           description:""`
	Status          string      `json:"status"           orm:"status"           description:""`
	CurrentValue    float64     `json:"current_value"    orm:"current_value"    description:""`
	ThresholdValue  float64     `json:"threshold_value"  orm:"threshold_value"  description:""`
	StartedAt       *gtime.Time `json:"started_at"       orm:"started_at"       description:""`
	LastSeenAt      *gtime.Time `json:"last_seen_at"     orm:"last_seen_at"     description:""`
	AcknowledgedBy  int64       `json:"acknowledged_by"  orm:"acknowledged_by"  description:""`
	AcknowledgedAt  *gtime.Time `json:"acknowledged_at"  orm:"acknowledged_at"  description:""`
	ResolvedBy      int64       `json:"resolved_by"      orm:"resolved_by"      description:""`
	ResolvedAt      *gtime.Time `json:"resolved_at"      orm:"resolved_at"      description:""`
	OccurrenceCount int         `json:"occurrence_count" orm:"occurrence_count" description:""`
	Summary         string      `json:"summary"          orm:"summary"          description:""`
	TextParams      *gjson.Json `json:"text_params"      orm:"text_params"      description:"summary 的参数：摘要存翻译编码，读出时按查看人的语言渲染"`
	Detail          *gjson.Json `json:"detail"           orm:"detail"           description:""`
	CreatedAt       *gtime.Time `json:"created_at"       orm:"created_at"       description:""`
	UpdatedAt       *gtime.Time `json:"updated_at"       orm:"updated_at"       description:""`
	DeletedAt       *gtime.Time `json:"deleted_at"       orm:"deleted_at"       description:""`
}
