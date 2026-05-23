// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// AdminRoleMenu is the golang structure of table admin_role_menu for DAO operations like Where/Data.
type AdminRoleMenu struct {
	g.Meta    `orm:"table:admin_role_menu, do:true"`
	Id        any         //
	TenantId  any         //
	RoleId    any         //
	MenuId    any         //
	CreatedAt *gtime.Time //
}
