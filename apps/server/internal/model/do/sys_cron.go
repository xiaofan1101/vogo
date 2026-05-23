// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// SysCron is the golang structure of table sys_cron for DAO operations like Where/Data.
type SysCron struct {
	g.Meta         `orm:"table:sys_cron, do:true"`
	Id             any         //
	TenantId       any         //
	Name           any         //
	GroupName      any         //
	InvokeTarget   any         //
	CronExpression any         //
	MisfirePolicy  any         //
	Concurrent     any         //
	Status         any         //
	Sort           any         //
	Remark         any         //
	CreatedBy      any         //
	UpdatedBy      any         //
	DeletedBy      any         //
	CreatedAt      *gtime.Time //
	UpdatedAt      *gtime.Time //
	DeletedAt      *gtime.Time //
}
