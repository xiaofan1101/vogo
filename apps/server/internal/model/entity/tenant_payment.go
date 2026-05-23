// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantPayment is the golang structure for table tenant_payment.
type TenantPayment struct {
	Id              string      `json:"id"                orm:"id"                description:""`
	TenantId        string      `json:"tenant_id"         orm:"tenant_id"         description:""`
	OrderId         string      `json:"order_id"          orm:"order_id"          description:""`
	Provider        string      `json:"provider"          orm:"provider"          description:""`
	ProviderTradeNo string      `json:"provider_trade_no" orm:"provider_trade_no" description:""`
	CallbackId      string      `json:"callback_id"       orm:"callback_id"       description:""`
	AmountCents     int64       `json:"amount_cents"      orm:"amount_cents"      description:""`
	Status          string      `json:"status"            orm:"status"            description:""`
	RawPayload      *gjson.Json `json:"raw_payload"       orm:"raw_payload"       description:""`
	PaidAt          *gtime.Time `json:"paid_at"           orm:"paid_at"           description:""`
	CreatedAt       *gtime.Time `json:"created_at"        orm:"created_at"        description:""`
}
