// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// AdminUserRole is the golang structure for table admin_user_role.
type AdminUserRole struct {
	Id        int64       `json:"id"         orm:"id"         description:""`
	TenantId  string      `json:"tenant_id"  orm:"tenant_id"  description:""`
	UserId    int64       `json:"user_id"    orm:"user_id"    description:""`
	RoleId    int64       `json:"role_id"    orm:"role_id"    description:""`
	CreatedAt *gtime.Time `json:"created_at" orm:"created_at" description:""`
}
