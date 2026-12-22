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
	RequestId  any         // 管理员积分调整的租户级幂等标识，系统积分事件无需填写
	CreatedAt  *gtime.Time //
}
