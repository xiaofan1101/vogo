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
	g.Meta           `orm:"table:tenant_refund, do:true"`
	Id               any         //
	TenantId         any         //
	OrderId          any         //
	AmountCents      any         //
	Status           any         // 退款状态: pending/processing/success/closed/abnormal
	Reason           any         //
	RefundedAt       *gtime.Time //
	CreatedBy        any         //
	CreatedAt        *gtime.Time //
	Provider         any         // 退款申请时的支付渠道快照
	ProviderTradeNo  any         // 原成功支付的渠道交易号快照
	ProviderRefundNo any         // 渠道退款单号
	NextQueryAt      *gtime.Time // 下一次允许查询渠道退款状态的时间
	LastQueryAt      *gtime.Time // 最近一次查询渠道退款状态的时间
	LastErrorCode    any         // 最近查询错误分类，不保存渠道原始敏感响应
	UpdatedAt        *gtime.Time //
}
