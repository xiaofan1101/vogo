// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// SysRuleActionDefinition is the golang structure of table sys_rule_action_definition for DAO operations like Where/Data.
type SysRuleActionDefinition struct {
	g.Meta       `orm:"table:sys_rule_action_definition, do:true"`
	Id           any         //
	TenantId     any         //
	Scope        any         //
	ActionType   any         //
	ExecutorType any         //
	ActionGroup  any         //
	Title        any         //
	Description  any         //
	AsyncOnly    any         //
	ParamSchema  *gjson.Json //
	ConfigSchema *gjson.Json //
	Status       any         //
	Remark       any         //
	CreatedBy    any         //
	UpdatedBy    any         //
	DeletedBy    any         //
	CreatedAt    *gtime.Time //
	UpdatedAt    *gtime.Time //
	DeletedAt    *gtime.Time //
}
