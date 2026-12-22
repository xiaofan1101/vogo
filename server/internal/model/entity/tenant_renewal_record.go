// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantRenewalRecord is the golang structure for table tenant_renewal_record.
type TenantRenewalRecord struct {
	Id          string      `json:"id"            orm:"id"            description:""`
	TenantId    string      `json:"tenant_id"     orm:"tenant_id"     description:""`
	Source      string      `json:"source"        orm:"source"        description:"来源：platform 平台续费、order 续费订单付款"`
	OrderNo     string      `json:"order_no"      orm:"order_no"      description:"付款续费的订单号，平台续费为空"`
	OldExpireAt *gtime.Time `json:"old_expire_at" orm:"old_expire_at" description:"续费前到期时间"`
	NewExpireAt *gtime.Time `json:"new_expire_at" orm:"new_expire_at" description:"续费后到期时间"`
	OperatorId  int64       `json:"operator_id"   orm:"operator_id"   description:""`
	Remark      string      `json:"remark"        orm:"remark"        description:""`
	CreatedAt   *gtime.Time `json:"created_at"    orm:"created_at"    description:""`
}
