// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantQuota is the golang structure of table tenant_quota for DAO operations like Where/Data.
type TenantQuota struct {
	g.Meta     `orm:"table:tenant_quota, do:true"`
	Id         any         //
	TenantId   any         //
	QuotaKey   any         // 配额项: max_users/max_storage/max_apps
	QuotaValue any         // 覆盖值，0=不限制
	Status     any         //
	Sort       any         //
	Remark     any         //
	CreatedBy  any         //
	UpdatedBy  any         //
	DeletedBy  any         //
	CreatedAt  *gtime.Time //
	UpdatedAt  *gtime.Time //
	DeletedAt  *gtime.Time //
}
