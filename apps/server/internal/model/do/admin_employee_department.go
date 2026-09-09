// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// AdminEmployeeDepartment is the golang structure of table admin_employee_department for DAO operations like Where/Data.
type AdminEmployeeDepartment struct {
	g.Meta         `orm:"table:admin_employee_department, do:true"`
	Id             any         // 任职关系主键
	TenantId       any         // 可信租户标识，强制 RLS 隔离
	EmployeeId     any         // 同租户独立员工 ID
	IdentityId     any         // 产生本条任职的外部身份 ID
	ExternalDeptId any         // 来源稳定部门 ID 或带 LDAP 属性前缀的未解析值
	DeptId         any         // 映射到的本地部门 ID，0 表示待映射
	Status         any         // 任职状态：active/unresolved/missing
	UpdatedAt      *gtime.Time // 更新时间
}
