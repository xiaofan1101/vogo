// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// AdminRoleDept is the golang structure of table admin_role_dept for DAO operations like Where/Data.
type AdminRoleDept struct {
	g.Meta    `orm:"table:admin_role_dept, do:true"`
	Id        any         //
	TenantId  any         //
	RoleId    any         //
	DeptId    any         //
	CreatedBy any         //
	CreatedAt *gtime.Time //
}
