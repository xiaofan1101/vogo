// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantMemberSmsBudget is the golang structure of table tenant_member_sms_budget for DAO operations like Where/Data.
type TenantMemberSmsBudget struct {
	g.Meta        `orm:"table:tenant_member_sms_budget, do:true"`
	Id            any         //
	TenantId      any         // 可信租户；ORM 显式携带并使用事务 RLS
	BucketKind    any         //
	BucketKeyHash any         //
	WindowStart   *gtime.Time //
	ReservedCount any         //
	Generation    any         //
	LastSentAt    *gtime.Time //
	ExpiresAt     *gtime.Time //
}
