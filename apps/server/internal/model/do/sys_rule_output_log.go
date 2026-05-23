// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// SysRuleOutputLog is the golang structure of table sys_rule_output_log for DAO operations like Where/Data.
type SysRuleOutputLog struct {
	g.Meta    `orm:"table:sys_rule_output_log, do:true"`
	Id        any         //
	TenantId  any         //
	SinkId    any         //
	SinkCode  any         //
	SinkType  any         //
	EventType any         //
	Payload   *gjson.Json //
	Status    any         //
	Error     any         //
	CreatedAt *gtime.Time //
}
