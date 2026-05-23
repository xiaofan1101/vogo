// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantMember is the golang structure of table tenant_member for DAO operations like Where/Data.
type TenantMember struct {
	g.Meta      `orm:"table:tenant_member, do:true"`
	Id          any         //
	TenantId    any         //
	Username    any         //
	Phone       any         //
	Email       any         //
	Password    any         //
	Nickname    any         //
	Avatar      any         //
	Gender      any         //
	LevelId     any         //
	Points      any         //
	Status      any         //
	RegisterAt  *gtime.Time //
	RegisterIp  any         //
	LastLoginAt *gtime.Time //
	Remark      any         //
	CreatedBy   any         //
	UpdatedBy   any         //
	DeletedBy   any         //
	CreatedAt   *gtime.Time //
	UpdatedAt   *gtime.Time //
	DeletedAt   *gtime.Time //
}
