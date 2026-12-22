// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// PlatformMemberOauthAppTenant is the golang structure for table platform_member_oauth_app_tenant.
type PlatformMemberOauthAppTenant struct {
	Id        int64       `json:"id"         orm:"id"         description:""`
	AppId     int64       `json:"app_id"     orm:"app_id"     description:""`
	TenantId  string      `json:"tenant_id"  orm:"tenant_id"  description:""`
	Status    int         `json:"status"     orm:"status"     description:""`
	Version   int64       `json:"version"    orm:"version"    description:""`
	CreatedAt *gtime.Time `json:"created_at" orm:"created_at" description:""`
}
