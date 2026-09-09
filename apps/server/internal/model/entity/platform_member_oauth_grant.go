// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// PlatformMemberOauthGrant is the golang structure for table platform_member_oauth_grant.
type PlatformMemberOauthGrant struct {
	Id                     int64       `json:"id"                      orm:"id"                      description:""`
	AppId                  int64       `json:"app_id"                  orm:"app_id"                  description:""`
	AuthorizationNamespace string      `json:"authorization_namespace" orm:"authorization_namespace" description:""`
	SubjectHash            string      `json:"subject_hash"            orm:"subject_hash"            description:""`
	Status                 string      `json:"status"                  orm:"status"                  description:""`
	Generation             int64       `json:"generation"              orm:"generation"              description:""`
	ActiveReferenceCount   int64       `json:"active_reference_count"  orm:"active_reference_count"  description:""`
	CredentialCipher       string      `json:"credential_cipher"       orm:"credential_cipher"       description:""`
	UpdatedAt              *gtime.Time `json:"updated_at"              orm:"updated_at"              description:""`
}
