// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// SysRuleEventQueue is the golang structure of table sys_rule_event_queue for DAO operations like Where/Data.
type SysRuleEventQueue struct {
	g.Meta      `orm:"table:sys_rule_event_queue, do:true"`
	Id          any         //
	TenantId    any         //
	EventType   any         //
	Payload     *gjson.Json //
	Status      any         //
	RetryCount  any         //
	Error       any         //
	ScheduledAt *gtime.Time //
	ProcessedAt *gtime.Time //
	CreatedAt   *gtime.Time //
	UpdatedAt   *gtime.Time //
}
