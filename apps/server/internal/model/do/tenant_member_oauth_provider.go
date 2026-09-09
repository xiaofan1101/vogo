// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantMemberOauthProvider is the golang structure of table tenant_member_oauth_provider for DAO operations like Where/Data.
type TenantMemberOauthProvider struct {
	g.Meta            `orm:"table:tenant_member_oauth_provider, do:true"`
	Id                any         //
	TenantId          any         // 可信租户；ORM 显式携带并使用事务 RLS
	Provider          any         //
	Mode              any         //
	PlatformAppId     any         //
	ClientId          any         //
	IdentityNamespace any         //
	CredentialsCipher any         //
	Status            any         //
	Version           any         //
	SecurityVersion   any         //
	AllowRegistration any         //
	IsPrimary         any         //
	MigrationUntil    *gtime.Time //
	CreatedAt         *gtime.Time //
	UpdatedAt         *gtime.Time //
}
