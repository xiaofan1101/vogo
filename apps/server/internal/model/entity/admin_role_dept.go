// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// AdminRoleDept is the golang structure for table admin_role_dept.
type AdminRoleDept struct {
	Id        int64       `json:"id"         orm:"id"         description:""`
	TenantId  string      `json:"tenant_id"  orm:"tenant_id"  description:""`
	RoleId    int64       `json:"role_id"    orm:"role_id"    description:""`
	DeptId    int64       `json:"dept_id"    orm:"dept_id"    description:""`
	CreatedBy int64       `json:"created_by" orm:"created_by" description:""`
	CreatedAt *gtime.Time `json:"created_at" orm:"created_at" description:""`
}
