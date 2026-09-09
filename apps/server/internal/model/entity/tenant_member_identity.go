// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantMemberIdentity is the golang structure for table tenant_member_identity.
type TenantMemberIdentity struct {
	Id                  int64       `json:"id"                    orm:"id"                    description:""`
	TenantId            string      `json:"tenant_id"             orm:"tenant_id"             description:"可信租户；ORM 显式携带并使用事务 RLS"`
	MemberId            int64       `json:"member_id"             orm:"member_id"             description:""`
	Provider            string      `json:"provider"              orm:"provider"              description:""`
	IdentityNamespace   string      `json:"identity_namespace"    orm:"identity_namespace"    description:""`
	Subject             string      `json:"subject"               orm:"subject"               description:""`
	UnionSubject        string      `json:"union_subject"         orm:"union_subject"         description:""`
	Status              string      `json:"status"                orm:"status"                description:""`
	LastProviderId      int64       `json:"last_provider_id"      orm:"last_provider_id"      description:""`
	UpstreamGrantId     int64       `json:"upstream_grant_id"     orm:"upstream_grant_id"     description:""`
	SecurityVersion     int64       `json:"security_version"      orm:"security_version"      description:""`
	DisplayName         string      `json:"display_name"          orm:"display_name"          description:""`
	CredentialCipher    string      `json:"credential_cipher"     orm:"credential_cipher"     description:""`
	LastAuthenticatedAt *gtime.Time `json:"last_authenticated_at" orm:"last_authenticated_at" description:""`
	CreatedAt           *gtime.Time `json:"created_at"            orm:"created_at"            description:""`
	UpdatedAt           *gtime.Time `json:"updated_at"            orm:"updated_at"            description:""`
}
