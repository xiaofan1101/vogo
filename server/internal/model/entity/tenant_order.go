// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantOrder is the golang structure for table tenant_order.
type TenantOrder struct {
	Id          string      `json:"id"           orm:"id"           description:""`
	OrderNo     string      `json:"order_no"     orm:"order_no"     description:""`
	TenantId    string      `json:"tenant_id"    orm:"tenant_id"    description:""`
	PackageId   string      `json:"package_id"   orm:"package_id"   description:""`
	Subject     string      `json:"subject"      orm:"subject"      description:""`
	AmountCents int64       `json:"amount_cents" orm:"amount_cents" description:""`
	Currency    string      `json:"currency"     orm:"currency"     description:""`
	Months      int         `json:"months"       orm:"months"       description:""`
	Status      int         `json:"status"       orm:"status"       description:"状态: 1待支付 2已支付 3已关闭"`
	PayMethod   string      `json:"pay_method"   orm:"pay_method"   description:""`
	PaidAt      *gtime.Time `json:"paid_at"      orm:"paid_at"      description:""`
	Remark      string      `json:"remark"       orm:"remark"       description:""`
	CreatedBy   int64       `json:"created_by"   orm:"created_by"   description:""`
	UpdatedBy   int64       `json:"updated_by"   orm:"updated_by"   description:""`
	DeletedBy   int64       `json:"deleted_by"   orm:"deleted_by"   description:""`
	CreatedAt   *gtime.Time `json:"created_at"   orm:"created_at"   description:""`
	UpdatedAt   *gtime.Time `json:"updated_at"   orm:"updated_at"   description:""`
	DeletedAt   *gtime.Time `json:"deleted_at"   orm:"deleted_at"   description:""`
	OrderType   string      `json:"order_type"   orm:"order_type"   description:"订单类型: platform平台建单 renewal租户续费申请"`
}
