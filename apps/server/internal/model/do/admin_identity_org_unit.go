// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// AdminIdentityOrgUnit is the golang structure of table admin_identity_org_unit for DAO operations like Where/Data.
type AdminIdentityOrgUnit struct {
	g.Meta           `orm:"table:admin_identity_org_unit, do:true"`
	Id               any         //
	TenantId         any         // 可信租户上下文，显式查询条件与强制 RLS 同时生效
	SourceId         any         // 同租户 admin_identity_source.id；身份源仅停用不硬删除
	ExternalId       any         // 来源内稳定对象 ID，改名移动不改变绑定
	ParentExternalId any         // 来源组织父 ID；空值为导入根
	DeptId           any         // 同租户生成部门的强关系，源部门失联只标记缺失，业务部门保留历史
	Status           any         // 业务状态，不等同本地后台账号启停状态
	UpdatedAt        *gtime.Time // 更新时间
	ExternalName     any         // 来源部门名称，用于查看来源树
}
