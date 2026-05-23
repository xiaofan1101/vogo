// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// PlatformAuditLog is the golang structure of table platform_audit_log for DAO operations like Where/Data.
type PlatformAuditLog struct {
	g.Meta     `orm:"table:platform_audit_log, do:true"`
	Id         any         //
	Module     any         //
	Action     any         //
	TargetId   any         //
	ActorId    any         //
	ActorName  any         //
	TraceId    any         //
	BeforeData *gjson.Json //
	AfterData  *gjson.Json //
	CreatedAt  *gtime.Time //
}
