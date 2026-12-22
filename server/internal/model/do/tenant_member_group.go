// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantMemberGroup is the golang structure of table tenant_member_group for DAO operations like Where/Data.
type TenantMemberGroup struct {
	g.Meta    `orm:"table:tenant_member_group, do:true"`
	Id        any         //
	TenantId  any         //
	Name      any         //
	Code      any         //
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
