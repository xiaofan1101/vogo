// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// PlatformMemberOauthApp is the golang structure for table platform_member_oauth_app.
type PlatformMemberOauthApp struct {
	Id                int64       `json:"id"                 orm:"id"                 description:""`
	Provider          string      `json:"provider"           orm:"provider"           description:""`
	Name              string      `json:"name"               orm:"name"               description:""`
	ClientId          string      `json:"client_id"          orm:"client_id"          description:""`
	IdentityNamespace string      `json:"identity_namespace" orm:"identity_namespace" description:""`
	CredentialsCipher string      `json:"credentials_cipher" orm:"credentials_cipher" description:""`
	Status            int         `json:"status"             orm:"status"             description:""`
	Version           int64       `json:"version"            orm:"version"            description:""`
	SecurityVersion   int64       `json:"security_version"   orm:"security_version"   description:""`
	CreatedAt         *gtime.Time `json:"created_at"         orm:"created_at"         description:""`
	UpdatedAt         *gtime.Time `json:"updated_at"         orm:"updated_at"         description:""`
}
