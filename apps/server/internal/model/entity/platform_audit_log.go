// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"
)

// PlatformAuditLog is the golang structure for table platform_audit_log.
type PlatformAuditLog struct {
	Id         string      `json:"id"          orm:"id"          description:""`
	Module     string      `json:"module"      orm:"module"      description:""`
	Action     string      `json:"action"      orm:"action"      description:""`
	TargetId   string      `json:"target_id"   orm:"target_id"   description:""`
	ActorId    int64       `json:"actor_id"    orm:"actor_id"    description:""`
	ActorName  string      `json:"actor_name"  orm:"actor_name"  description:""`
	TraceId    string      `json:"trace_id"    orm:"trace_id"    description:""`
	BeforeData *gjson.Json `json:"before_data" orm:"before_data" description:""`
	AfterData  *gjson.Json `json:"after_data"  orm:"after_data"  description:""`
	CreatedAt  *gtime.Time `json:"created_at"  orm:"created_at"  description:""`
}
