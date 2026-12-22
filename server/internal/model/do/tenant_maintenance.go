// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantMaintenance is the golang structure of table tenant_maintenance for DAO operations like Where/Data.
type TenantMaintenance struct {
	g.Meta        `orm:"table:tenant_maintenance, do:true"`
	TenantId      any         //
	StartedAt     *gtime.Time // 进入维护的时间
	StartedBy     any         // 设为维护的平台用户
	StartedByName any         // 设为维护的平台用户的账号名
}
