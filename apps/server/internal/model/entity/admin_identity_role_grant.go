// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// AdminIdentityRoleGrant is the golang structure for table admin_identity_role_grant.
type AdminIdentityRoleGrant struct {
	Id         int64       `json:"id"          orm:"id"          description:""`
	TenantId   string      `json:"tenant_id"   orm:"tenant_id"   description:"可信租户上下文，显式查询条件与强制 RLS 同时生效"`
	SourceId   int64       `json:"source_id"   orm:"source_id"   description:"同租户 admin_identity_source.id；身份源仅停用不硬删除"`
	IdentityId int64       `json:"identity_id" orm:"identity_id" description:"同租户、同来源 admin_external_identity.id"`
	MappingId  int64       `json:"mapping_id"  orm:"mapping_id"  description:"同租户、同来源 admin_identity_mapping.id"`
	UserId     int64       `json:"user_id"     orm:"user_id"     description:"同租户后台用户强关系；撤销身份或删除账号时清理该派生授权"`
	RoleId     int64       `json:"role_id"     orm:"role_id"     description:"同租户非内置角色，始终复验有效性"`
	CreatedAt  *gtime.Time `json:"created_at"  orm:"created_at"  description:"创建时间"`
}
