// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantPaymentReconcile is the golang structure of table tenant_payment_reconcile for DAO operations like Where/Data.
type TenantPaymentReconcile struct {
	g.Meta          `orm:"table:tenant_payment_reconcile, do:true"`
	Id              any         //
	TenantId        any         //
	PaymentId       any         //
	OrderId         any         //
	Provider        any         //
	ProviderTradeNo any         //
	Status          any         //
	DiffCents       any         //
	CheckedAt       *gtime.Time //
	CreatedAt       *gtime.Time //
}
