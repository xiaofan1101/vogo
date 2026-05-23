// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// AdminUserRole is the golang structure of table admin_user_role for DAO operations like Where/Data.
type AdminUserRole struct {
	g.Meta    `orm:"table:admin_user_role, do:true"`
	Id        any         //
	TenantId  any         //
	UserId    any         //
	RoleId    any         //
	CreatedAt *gtime.Time //
}
