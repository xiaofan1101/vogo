// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// PlatformMemberOauthGrant is the golang structure of table platform_member_oauth_grant for DAO operations like Where/Data.
type PlatformMemberOauthGrant struct {
	g.Meta                 `orm:"table:platform_member_oauth_grant, do:true"`
	Id                     any         //
	AppId                  any         //
	AuthorizationNamespace any         //
	SubjectHash            any         //
	Status                 any         //
	Generation             any         //
	ActiveReferenceCount   any         //
	CredentialCipher       any         //
	UpdatedAt              *gtime.Time //
}
