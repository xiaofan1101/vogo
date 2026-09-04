// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantMemberGroupMenu is the golang structure of table tenant_member_group_menu for DAO operations like Where/Data.
type TenantMemberGroupMenu struct {
	g.Meta    `orm:"table:tenant_member_group_menu, do:true"`
	Id        any         //
	TenantId  any         //
	GroupId   any         //
	MenuId    any         //
	CreatedAt *gtime.Time //
}
