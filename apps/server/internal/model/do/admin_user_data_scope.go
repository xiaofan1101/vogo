// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// AdminUserDataScope is the golang structure of table admin_user_data_scope for DAO operations like Where/Data.
type AdminUserDataScope struct {
	g.Meta    `orm:"table:admin_user_data_scope, do:true"`
	Id        any         //
	TenantId  any         //
	UserId    any         //
	DeptId    any         //
	CreatedBy any         //
	CreatedAt *gtime.Time //
}
