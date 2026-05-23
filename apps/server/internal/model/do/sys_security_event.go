// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// SysSecurityEvent is the golang structure of table sys_security_event for DAO operations like Where/Data.
type SysSecurityEvent struct {
	g.Meta        `orm:"table:sys_security_event, do:true"`
	Id            any         //
	TenantId      any         //
	EventType     any         //
	AttackType    any         //
	RiskLevel     any         //
	RiskScore     any         //
	SourceIp      any         //
	Username      any         //
	UserId        any         //
	Path          any         //
	Method        any         //
	UserAgent     any         //
	Evidence      *gjson.Json //
	Status        any         //
	MatchedRuleId any         //
	HandledBy     any         //
	HandledRemark any         //
	HandledAt     *gtime.Time //
	CreatedAt     *gtime.Time //
}
