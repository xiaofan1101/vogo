// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantOrder is the golang structure of table tenant_order for DAO operations like Where/Data.
type TenantOrder struct {
	g.Meta      `orm:"table:tenant_order, do:true"`
	Id          any         //
	OrderNo     any         //
	TenantId    any         //
	PackageId   any         //
	Subject     any         //
	AmountCents any         //
	Currency    any         //
	Months      any         //
	Status      any         // 状态: 1待支付 2已支付 3已关闭
	PayMethod   any         //
	PaidAt      *gtime.Time //
	Remark      any         //
	CreatedBy   any         //
	UpdatedBy   any         //
	DeletedBy   any         //
	CreatedAt   *gtime.Time //
	UpdatedAt   *gtime.Time //
	DeletedAt   *gtime.Time //
	OrderType   any         // 订单类型: platform平台建单 renewal租户续费申请
}
