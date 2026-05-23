// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantPackageSyncRecord is the golang structure of table tenant_package_sync_record for DAO operations like Where/Data.
type TenantPackageSyncRecord struct {
	g.Meta         `orm:"table:tenant_package_sync_record, do:true"`
	Id             any         //
	PackageId      any         //
	PackageVersion any         //
	TenantCount    any         //
	AddOnly        any         //
	OperatorId     any         //
	Status         any         //
	Error          any         //
	CreatedAt      *gtime.Time //
}
