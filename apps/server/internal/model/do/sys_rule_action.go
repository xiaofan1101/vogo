// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// SysRuleAction is the golang structure of table sys_rule_action for DAO operations like Where/Data.
type SysRuleAction struct {
	g.Meta       `orm:"table:sys_rule_action, do:true"`
	Id           any         //
	TenantId     any         //
	RuleId       any         //
	ActionType   any         //
	ActionParams *gjson.Json //
	Sort         any         //
	Status       any         //
	CreatedBy    any         //
	UpdatedBy    any         //
	DeletedBy    any         //
	CreatedAt    *gtime.Time //
	UpdatedAt    *gtime.Time //
	DeletedAt    *gtime.Time //
}
