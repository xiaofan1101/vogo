// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantRefund is the golang structure of table tenant_refund for DAO operations like Where/Data.
type TenantRefund struct {
	g.Meta      `orm:"table:tenant_refund, do:true"`
	Id          any         //
	TenantId    any         //
	OrderId     any         //
	AmountCents any         //
	Status      any         //
	Reason      any         //
	RefundedAt  *gtime.Time //
	CreatedBy   any         //
	CreatedAt   *gtime.Time //
}
