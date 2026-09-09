// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// PlatformMemberOauthAppTenant is the golang structure of table platform_member_oauth_app_tenant for DAO operations like Where/Data.
type PlatformMemberOauthAppTenant struct {
	g.Meta    `orm:"table:platform_member_oauth_app_tenant, do:true"`
	Id        any         //
	AppId     any         //
	TenantId  any         //
	Status    any         //
	Version   any         //
	CreatedAt *gtime.Time //
}
