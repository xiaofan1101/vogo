// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantRenewalRecord is the golang structure of table tenant_renewal_record for DAO operations like Where/Data.
type TenantRenewalRecord struct {
	g.Meta      `orm:"table:tenant_renewal_record, do:true"`
	Id          any         //
	TenantId    any         //
	Months      any         // 续费月数
	OldExpireAt *gtime.Time // 续费前到期时间
	NewExpireAt *gtime.Time // 续费后到期时间
	OperatorId  any         //
	Remark      any         //
	CreatedAt   *gtime.Time //
}
