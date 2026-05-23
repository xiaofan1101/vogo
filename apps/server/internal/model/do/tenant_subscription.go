// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantSubscription is the golang structure of table tenant_subscription for DAO operations like Where/Data.
type TenantSubscription struct {
	g.Meta    `orm:"table:tenant_subscription, do:true"`
	Id        any         //
	TenantId  any         //
	PackageId any         //
	Status    any         //
	StartAt   *gtime.Time //
	ExpireAt  *gtime.Time //
	AutoRenew any         //
	Remark    any         //
	CreatedBy any         //
	UpdatedBy any         //
	DeletedBy any         //
	CreatedAt *gtime.Time //
	UpdatedAt *gtime.Time //
	DeletedAt *gtime.Time //
}
