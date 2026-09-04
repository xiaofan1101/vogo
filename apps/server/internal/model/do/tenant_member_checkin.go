// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantMemberCheckin is the golang structure of table tenant_member_checkin for DAO operations like Where/Data.
type TenantMemberCheckin struct {
	g.Meta       `orm:"table:tenant_member_checkin, do:true"`
	Id           any         //
	TenantId     any         //
	MemberId     any         //
	CheckinDate  *gtime.Time //
	RewardPoints any         //
	CreatedAt    *gtime.Time //
}
