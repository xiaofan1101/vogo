// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// AdminEmployeeDepartment is the golang structure for table admin_employee_department.
type AdminEmployeeDepartment struct {
	Id             int64       `json:"id"               orm:"id"               description:"任职关系主键"`
	TenantId       string      `json:"tenant_id"        orm:"tenant_id"        description:"可信租户标识，强制 RLS 隔离"`
	EmployeeId     int64       `json:"employee_id"      orm:"employee_id"      description:"同租户独立员工 ID"`
	IdentityId     int64       `json:"identity_id"      orm:"identity_id"      description:"产生本条任职的外部身份 ID"`
	ExternalDeptId string      `json:"external_dept_id" orm:"external_dept_id" description:"来源稳定部门 ID 或带 LDAP 属性前缀的未解析值"`
	DeptId         int64       `json:"dept_id"          orm:"dept_id"          description:"映射到的本地部门 ID，0 表示待映射"`
	Status         string      `json:"status"           orm:"status"           description:"任职状态：active/unresolved/missing"`
	UpdatedAt      *gtime.Time `json:"updated_at"       orm:"updated_at"       description:"更新时间"`
}
