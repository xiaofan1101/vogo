// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantMemberLoginLog is the golang structure of table tenant_member_login_log for DAO operations like Where/Data.
type TenantMemberLoginLog struct {
	g.Meta    `orm:"table:tenant_member_login_log, do:true"`
	Id        any         //
	TenantId  any         //
	MemberId  any         //
	Username  any         //
	Ip        any         //
	UserAgent any         //
	Success   any         //
	Message   any         //
	CreatedAt *gtime.Time //
}
