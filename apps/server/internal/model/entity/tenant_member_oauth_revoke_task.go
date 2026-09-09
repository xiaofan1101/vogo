// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantMemberOauthRevokeTask is the golang structure for table tenant_member_oauth_revoke_task.
type TenantMemberOauthRevokeTask struct {
	Id               int64       `json:"id"                orm:"id"                description:""`
	TenantId         string      `json:"tenant_id"         orm:"tenant_id"         description:"可信租户；ORM 显式携带并使用事务 RLS"`
	IdentityId       int64       `json:"identity_id"       orm:"identity_id"       description:""`
	GrantId          int64       `json:"grant_id"          orm:"grant_id"          description:""`
	ProviderId       int64       `json:"provider_id"       orm:"provider_id"       description:""`
	Generation       int64       `json:"generation"        orm:"generation"        description:""`
	IdempotencyKey   string      `json:"idempotency_key"   orm:"idempotency_key"   description:""`
	Status           string      `json:"status"            orm:"status"            description:""`
	CredentialCipher string      `json:"credential_cipher" orm:"credential_cipher" description:""`
	Attempts         int         `json:"attempts"          orm:"attempts"          description:""`
	NextAttemptAt    *gtime.Time `json:"next_attempt_at"   orm:"next_attempt_at"   description:""`
	LeaseUntil       *gtime.Time `json:"lease_until"       orm:"lease_until"       description:""`
	LastErrorCode    string      `json:"last_error_code"   orm:"last_error_code"   description:""`
	CreatedAt        *gtime.Time `json:"created_at"        orm:"created_at"        description:""`
	UpdatedAt        *gtime.Time `json:"updated_at"        orm:"updated_at"        description:""`
}
