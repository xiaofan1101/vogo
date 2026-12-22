// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantPayment is the golang structure of table tenant_payment for DAO operations like Where/Data.
type TenantPayment struct {
	g.Meta          `orm:"table:tenant_payment, do:true"`
	Id              any         //
	TenantId        any         //
	OrderId         any         //
	Provider        any         //
	ProviderTradeNo any         //
	CallbackId      any         //
	AmountCents     any         //
	Status          any         //
	RawPayload      *gjson.Json //
	PaidAt          *gtime.Time //
	CreatedAt       *gtime.Time //
}
