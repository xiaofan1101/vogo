// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// AdminIdentityMapping is the golang structure of table admin_identity_mapping for DAO operations like Where/Data.
type AdminIdentityMapping struct {
	g.Meta        `orm:"table:admin_identity_mapping, do:true"`
	Id            any         //
	TenantId      any         // 可信租户上下文，显式查询条件与强制 RLS 同时生效
	SourceId      any         // 同租户 admin_identity_source.id；随未同步过账号和部门的身份源一起删除
	ExternalGroup any         // 直接组 DN、dept:组织ID 或 * 默认映射
	RoleId        any         // 同租户有效非内置角色；映射保存时校验授权边界，目标失效时授权失效
	CreatedAt     *gtime.Time // 创建时间
}
