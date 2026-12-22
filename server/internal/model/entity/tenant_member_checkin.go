// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantMemberCheckin is the golang structure for table tenant_member_checkin.
type TenantMemberCheckin struct {
	Id           int64       `json:"id"            orm:"id"            description:""`
	TenantId     string      `json:"tenant_id"     orm:"tenant_id"     description:""`
	MemberId     int64       `json:"member_id"     orm:"member_id"     description:""`
	CheckinDate  *gtime.Time `json:"checkin_date"  orm:"checkin_date"  description:""`
	RewardPoints int64       `json:"reward_points" orm:"reward_points" description:""`
	CreatedAt    *gtime.Time `json:"created_at"    orm:"created_at"    description:""`
}
