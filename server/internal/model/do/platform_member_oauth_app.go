// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// PlatformMemberOauthApp is the golang structure of table platform_member_oauth_app for DAO operations like Where/Data.
type PlatformMemberOauthApp struct {
	g.Meta            `orm:"table:platform_member_oauth_app, do:true"`
	Id                any         //
	Provider          any         //
	Name              any         //
	ClientId          any         //
	IdentityNamespace any         //
	CredentialsCipher any         //
	Status            any         //
	Version           any         //
	SecurityVersion   any         //
	CreatedAt         *gtime.Time //
	UpdatedAt         *gtime.Time //
}
