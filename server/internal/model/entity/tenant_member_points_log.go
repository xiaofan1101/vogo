// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantMemberPointsLog is the golang structure for table tenant_member_points_log.
type TenantMemberPointsLog struct {
	Id         int64       `json:"id"          orm:"id"          description:""`
	TenantId   string      `json:"tenant_id"   orm:"tenant_id"   description:""`
	MemberId   int64       `json:"member_id"   orm:"member_id"   description:""`
	ChangeType string      `json:"change_type" orm:"change_type" description:""`
	Points     int64       `json:"points"      orm:"points"      description:""`
	Balance    int64       `json:"balance"     orm:"balance"     description:""`
	Reason     string      `json:"reason"      orm:"reason"      description:""`
	CreatedBy  int64       `json:"created_by"  orm:"created_by"  description:""`
	RequestId  string      `json:"request_id"  orm:"request_id"  description:"管理员积分调整的租户级幂等标识，系统积分事件无需填写"`
	CreatedAt  *gtime.Time `json:"created_at"  orm:"created_at"  description:""`
}
