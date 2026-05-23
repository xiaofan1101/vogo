// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantMemberLevel is the golang structure of table tenant_member_level for DAO operations like Where/Data.
type TenantMemberLevel struct {
	g.Meta    `orm:"table:tenant_member_level, do:true"`
	Id        any         //
	TenantId  any         //
	Name      any         //
	Code      any         //
	PointsMin any         //
	Discount  any         //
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
