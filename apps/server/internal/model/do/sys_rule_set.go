// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// SysRuleSet is the golang structure of table sys_rule_set for DAO operations like Where/Data.
type SysRuleSet struct {
	g.Meta    `orm:"table:sys_rule_set, do:true"`
	Id        any         //
	TenantId  any         //
	Scope     any         //
	Name      any         //
	Code      any         //
	Scene     any         //
	Status    any         //
	Sort      any         //
	Remark    any         //
	CreatedBy any         //
	UpdatedBy any         //
	DeletedBy any         //
	CreatedAt *gtime.Time //
	UpdatedAt *gtime.Time //
	DeletedAt *gtime.Time //
}
