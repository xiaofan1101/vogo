// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantMemberIdentityEvent is the golang structure of table tenant_member_identity_event for DAO operations like Where/Data.
type TenantMemberIdentityEvent struct {
	g.Meta     `orm:"table:tenant_member_identity_event, do:true"`
	Id         any         //
	TenantId   any         // 可信租户；ORM 显式携带并使用事务 RLS
	MemberId   any         //
	IdentityId any         //
	Provider   any         //
	Action     any         //
	ResultCode any         //
	TraceId    any         //
	CreatedAt  *gtime.Time //
	EventAt    *gtime.Time // 经供应商签名验证的事件时间；撤销时间水位使用，普通审计允许为空
}
