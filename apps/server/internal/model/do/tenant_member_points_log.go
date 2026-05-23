// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantMemberPointsLog is the golang structure of table tenant_member_points_log for DAO operations like Where/Data.
type TenantMemberPointsLog struct {
	g.Meta     `orm:"table:tenant_member_points_log, do:true"`
	Id         any         //
	TenantId   any         //
	MemberId   any         //
	ChangeType any         //
	Points     any         //
	Balance    any         //
	Reason     any         //
	CreatedBy  any         //
	CreatedAt  *gtime.Time //
}
