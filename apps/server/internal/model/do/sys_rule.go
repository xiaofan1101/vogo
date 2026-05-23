// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// SysRule is the golang structure of table sys_rule for DAO operations like Where/Data.
type SysRule struct {
	g.Meta              `orm:"table:sys_rule, do:true"`
	Id                  any         //
	TenantId            any         //
	SetId               any         //
	Scope               any         //
	Name                any         //
	Code                any         //
	EventType           any         //
	DecisionType        any         //
	Decision            any         //
	ConditionExpression any         //
	ConditionJson       *gjson.Json //
	Priority            any         //
	StopOnMatch         any         //
	Status              any         //
	Remark              any         //
	CreatedBy           any         //
	UpdatedBy           any         //
	DeletedBy           any         //
	CreatedAt           *gtime.Time //
	UpdatedAt           *gtime.Time //
	DeletedAt           *gtime.Time //
}
