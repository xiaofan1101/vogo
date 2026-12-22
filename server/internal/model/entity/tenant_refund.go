// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantRefund is the golang structure for table tenant_refund.
type TenantRefund struct {
	Id               string      `json:"id"                 orm:"id"                 description:""`
	TenantId         string      `json:"tenant_id"          orm:"tenant_id"          description:""`
	OrderId          string      `json:"order_id"           orm:"order_id"           description:""`
	AmountCents      int64       `json:"amount_cents"       orm:"amount_cents"       description:""`
	Status           string      `json:"status"             orm:"status"             description:"退款状态: pending/processing/success/closed/abnormal"`
	Reason           string      `json:"reason"             orm:"reason"             description:""`
	RefundedAt       *gtime.Time `json:"refunded_at"        orm:"refunded_at"        description:""`
	CreatedBy        int64       `json:"created_by"         orm:"created_by"         description:""`
	CreatedAt        *gtime.Time `json:"created_at"         orm:"created_at"         description:""`
	Provider         string      `json:"provider"           orm:"provider"           description:"退款申请时的支付渠道快照"`
	ProviderTradeNo  string      `json:"provider_trade_no"  orm:"provider_trade_no"  description:"原成功支付的渠道交易号快照"`
	ProviderRefundNo string      `json:"provider_refund_no" orm:"provider_refund_no" description:"渠道退款单号"`
	NextQueryAt      *gtime.Time `json:"next_query_at"      orm:"next_query_at"      description:"下一次允许查询渠道退款状态的时间"`
	LastQueryAt      *gtime.Time `json:"last_query_at"      orm:"last_query_at"      description:"最近一次查询渠道退款状态的时间"`
	LastErrorCode    string      `json:"last_error_code"    orm:"last_error_code"    description:"最近查询错误分类，不保存渠道原始敏感响应"`
	UpdatedAt        *gtime.Time `json:"updated_at"         orm:"updated_at"         description:""`
}
