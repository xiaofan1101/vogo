// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// JobAlertRule is the golang structure of table job_alert_rule for DAO operations like Where/Data.
type JobAlertRule struct {
	g.Meta          `orm:"table:job_alert_rule, do:true"`
	Id              any         //
	TenantId        any         //
	JobId           any         //
	Name            any         //
	EventTypes      *gjson.Json //
	Channels        *gjson.Json //
	Receivers       *gjson.Json //
	CooldownSeconds any         //
	Status          any         //
	CreatedBy       any         //
	UpdatedBy       any         //
	DeletedBy       any         //
	CreatedAt       *gtime.Time //
	UpdatedAt       *gtime.Time //
	DeletedAt       *gtime.Time //
}
