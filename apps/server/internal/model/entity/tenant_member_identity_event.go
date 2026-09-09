// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantMemberIdentityEvent is the golang structure for table tenant_member_identity_event.
type TenantMemberIdentityEvent struct {
	Id         int64       `json:"id"          orm:"id"          description:""`
	TenantId   string      `json:"tenant_id"   orm:"tenant_id"   description:"可信租户；ORM 显式携带并使用事务 RLS"`
	MemberId   int64       `json:"member_id"   orm:"member_id"   description:""`
	IdentityId int64       `json:"identity_id" orm:"identity_id" description:""`
	Provider   string      `json:"provider"    orm:"provider"    description:""`
	Action     string      `json:"action"      orm:"action"      description:""`
	ResultCode string      `json:"result_code" orm:"result_code" description:""`
	TraceId    string      `json:"trace_id"    orm:"trace_id"    description:""`
	CreatedAt  *gtime.Time `json:"created_at"  orm:"created_at"  description:""`
	EventAt    *gtime.Time `json:"event_at"    orm:"event_at"    description:"经供应商签名验证的事件时间；撤销时间水位使用，普通审计允许为空"`
}
