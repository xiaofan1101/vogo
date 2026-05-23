// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantRefund is the golang structure for table tenant_refund.
type TenantRefund struct {
	Id          string      `json:"id"           orm:"id"           description:""`
	TenantId    string      `json:"tenant_id"    orm:"tenant_id"    description:""`
	OrderId     string      `json:"order_id"     orm:"order_id"     description:""`
	AmountCents int64       `json:"amount_cents" orm:"amount_cents" description:""`
	Status      string      `json:"status"       orm:"status"       description:""`
	Reason      string      `json:"reason"       orm:"reason"       description:""`
	RefundedAt  *gtime.Time `json:"refunded_at"  orm:"refunded_at"  description:""`
	CreatedBy   int64       `json:"created_by"   orm:"created_by"   description:""`
	CreatedAt   *gtime.Time `json:"created_at"   orm:"created_at"   description:""`
}
