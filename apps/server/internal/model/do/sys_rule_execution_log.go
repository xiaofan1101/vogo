// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// SysRuleExecutionLog is the golang structure of table sys_rule_execution_log for DAO operations like Where/Data.
type SysRuleExecutionLog struct {
	g.Meta       `orm:"table:sys_rule_execution_log, do:true"`
	Id           any         //
	TenantId     any         //
	RuleId       any         //
	EventType    any         //
	Decision     any         //
	Matched      any         //
	Input        *gjson.Json //
	Output       *gjson.Json //
	ActionResult *gjson.Json //
	Error        any         //
	Duration     any         //
	CreatedAt    *gtime.Time //
}
