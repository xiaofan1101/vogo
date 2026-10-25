// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// AdminIdentityMapping is the golang structure for table admin_identity_mapping.
type AdminIdentityMapping struct {
	Id            int64       `json:"id"             orm:"id"             description:""`
	TenantId      string      `json:"tenant_id"      orm:"tenant_id"      description:"可信租户上下文，显式查询条件与强制 RLS 同时生效"`
	SourceId      int64       `json:"source_id"      orm:"source_id"      description:"同租户 admin_identity_source.id；随未同步过账号和部门的身份源一起删除"`
	ExternalGroup string      `json:"external_group" orm:"external_group" description:"直接组 DN、dept:组织ID 或 * 默认映射"`
	RoleId        int64       `json:"role_id"        orm:"role_id"        description:"同租户有效非内置角色；映射保存时校验授权边界，目标失效时授权失效"`
	CreatedAt     *gtime.Time `json:"created_at"     orm:"created_at"     description:"创建时间"`
}
