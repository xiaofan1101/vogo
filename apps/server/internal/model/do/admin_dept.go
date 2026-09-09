// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// AdminDept is the golang structure of table admin_dept for DAO operations like Where/Data.
type AdminDept struct {
	g.Meta           `orm:"table:admin_dept, do:true"`
	Id               any         //
	TenantId         any         //
	IdentitySourceId any         // 组织同步来源；0 为手工部门，来源部门禁止手工修改组织归属
	Pid              any         // 父级ID
	Level            any         // 层级深度
	TreePath         any         // 关系路径
	Name             any         // 部门名称
	Leader           any         // 负责人
	Phone            any         // 联系电话
	Email            any         // 邮箱
	Status           any         //
	Sort             any         //
	Remark           any         //
	CreatedBy        any         //
	UpdatedBy        any         //
	DeletedBy        any         //
	CreatedAt        *gtime.Time //
	UpdatedAt        *gtime.Time //
	DeletedAt        *gtime.Time //
	DeleteBatchId    any         // 当前软删除所属批次；仅恢复同一主记录删除带走的关联，NULL 表示活动记录或独立解绑
}
