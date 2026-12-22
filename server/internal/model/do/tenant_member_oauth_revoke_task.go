// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantMemberOauthRevokeTask is the golang structure of table tenant_member_oauth_revoke_task for DAO operations like Where/Data.
type TenantMemberOauthRevokeTask struct {
	g.Meta           `orm:"table:tenant_member_oauth_revoke_task, do:true"`
	Id               any         //
	TenantId         any         // 可信租户；ORM 显式携带并使用事务 RLS
	IdentityId       any         //
	GrantId          any         //
	ProviderId       any         //
	Generation       any         //
	IdempotencyKey   any         //
	Status           any         //
	CredentialCipher any         //
	Attempts         any         //
	NextAttemptAt    *gtime.Time //
	LeaseUntil       *gtime.Time //
	LastErrorCode    any         //
	CreatedAt        *gtime.Time //
	UpdatedAt        *gtime.Time //
}
