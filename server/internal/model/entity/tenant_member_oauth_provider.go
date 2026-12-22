// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantMemberOauthProvider is the golang structure for table tenant_member_oauth_provider.
type TenantMemberOauthProvider struct {
	Id                int64       `json:"id"                 orm:"id"                 description:""`
	TenantId          string      `json:"tenant_id"          orm:"tenant_id"          description:"可信租户；ORM 显式携带并使用事务 RLS"`
	Provider          string      `json:"provider"           orm:"provider"           description:""`
	Mode              string      `json:"mode"               orm:"mode"               description:""`
	PlatformAppId     int64       `json:"platform_app_id"    orm:"platform_app_id"    description:""`
	ClientId          string      `json:"client_id"          orm:"client_id"          description:""`
	IdentityNamespace string      `json:"identity_namespace" orm:"identity_namespace" description:""`
	CredentialsCipher string      `json:"credentials_cipher" orm:"credentials_cipher" description:""`
	Status            int         `json:"status"             orm:"status"             description:""`
	Version           int64       `json:"version"            orm:"version"            description:""`
	SecurityVersion   int64       `json:"security_version"   orm:"security_version"   description:""`
	AllowRegistration bool        `json:"allow_registration" orm:"allow_registration" description:""`
	IsPrimary         bool        `json:"is_primary"         orm:"is_primary"         description:""`
	MigrationUntil    *gtime.Time `json:"migration_until"    orm:"migration_until"    description:""`
	CreatedAt         *gtime.Time `json:"created_at"         orm:"created_at"         description:""`
	UpdatedAt         *gtime.Time `json:"updated_at"         orm:"updated_at"         description:""`
}
