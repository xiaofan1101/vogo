// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantMemberLoginLog is the golang structure for table tenant_member_login_log.
type TenantMemberLoginLog struct {
	Id        int64       `json:"id"         orm:"id"         description:""`
	TenantId  string      `json:"tenant_id"  orm:"tenant_id"  description:""`
	MemberId  int64       `json:"member_id"  orm:"member_id"  description:""`
	Username  string      `json:"username"   orm:"username"   description:""`
	Ip        string      `json:"ip"         orm:"ip"         description:""`
	UserAgent string      `json:"user_agent" orm:"user_agent" description:""`
	Success   bool        `json:"success"    orm:"success"    description:""`
	Message   string      `json:"message"    orm:"message"    description:""`
	CreatedAt *gtime.Time `json:"created_at" orm:"created_at" description:""`
}
