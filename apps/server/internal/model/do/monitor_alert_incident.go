// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// MonitorAlertIncident is the golang structure of table monitor_alert_incident for DAO operations like Where/Data.
type MonitorAlertIncident struct {
	g.Meta          `orm:"table:monitor_alert_incident, do:true"`
	Id              any         //
	TenantId        any         //
	RuleId          any         //
	DedupeKey       any         //
	Metric          any         //
	Status          any         //
	CurrentValue    any         //
	ThresholdValue  any         //
	StartedAt       *gtime.Time //
	LastSeenAt      *gtime.Time //
	AcknowledgedBy  any         //
	AcknowledgedAt  *gtime.Time //
	ResolvedBy      any         //
	ResolvedAt      *gtime.Time //
	OccurrenceCount any         //
	Summary         any         //
	TextParams      *gjson.Json // summary 的参数：摘要存翻译编码，读出时按查看人的语言渲染
	Detail          *gjson.Json //
	CreatedAt       *gtime.Time //
	UpdatedAt       *gtime.Time //
	DeletedAt       *gtime.Time //
}
