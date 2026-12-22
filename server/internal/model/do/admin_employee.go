// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// AdminEmployee is the golang structure of table admin_employee for DAO operations like Where/Data.
type AdminEmployee struct {
	g.Meta            `orm:"table:admin_employee, do:true"`
	Id                any         // 员工主键
	TenantId          any         // 可信租户标识，强制 RLS 隔离
	PrimaryIdentityId any         // 资料主身份，同租户外部身份强关系；本地维护人员为 NULL
	UserId            any         // 可选的同租户后台账号；软删除保留，硬删除时目录人员解除关联、本地人员随账号移除
	PrimaryDeptId     any         // 员工主部门，0 表示待确认，不直接授予数据权限
	PrimaryMode       any         // 主部门依据：pending/single/upstream/manual
	MergedIntoId      any         // 显式关联后的目标员工 ID，0 表示当前主记录
	Version           any         // 同步及人工调整的乐观锁版本
	CreatedBy         any         // 创建人
	UpdatedBy         any         // 最后操作人
	CreatedAt         *gtime.Time // 创建时间
	UpdatedAt         *gtime.Time // 更新时间
}
