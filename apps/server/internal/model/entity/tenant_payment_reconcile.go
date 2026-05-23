// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantPaymentReconcile is the golang structure for table tenant_payment_reconcile.
type TenantPaymentReconcile struct {
	Id              string      `json:"id"                orm:"id"                description:""`
	TenantId        string      `json:"tenant_id"         orm:"tenant_id"         description:""`
	PaymentId       string      `json:"payment_id"        orm:"payment_id"        description:""`
	OrderId         string      `json:"order_id"          orm:"order_id"          description:""`
	Provider        string      `json:"provider"          orm:"provider"          description:""`
	ProviderTradeNo string      `json:"provider_trade_no" orm:"provider_trade_no" description:""`
	Status          string      `json:"status"            orm:"status"            description:""`
	DiffCents       int64       `json:"diff_cents"        orm:"diff_cents"        description:""`
	CheckedAt       *gtime.Time `json:"checked_at"        orm:"checked_at"        description:""`
	CreatedAt       *gtime.Time `json:"created_at"        orm:"created_at"        description:""`
}
