// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// AdminIdentityRoleGrant is the golang structure of table admin_identity_role_grant for DAO operations like Where/Data.
type AdminIdentityRoleGrant struct {
	g.Meta     `orm:"table:admin_identity_role_grant, do:true"`
	Id         any         //
	TenantId   any         // 可信租户上下文，显式查询条件与强制 RLS 同时生效
	SourceId   any         // 同租户 admin_identity_source.id；身份源仅停用不硬删除
	IdentityId any         // 同租户、同来源 admin_external_identity.id
	MappingId  any         // 同租户、同来源 admin_identity_mapping.id
	UserId     any         // 同租户后台用户强关系；撤销身份或删除账号时清理该派生授权
	RoleId     any         // 同租户非内置角色，始终复验有效性
	CreatedAt  *gtime.Time // 创建时间
}
