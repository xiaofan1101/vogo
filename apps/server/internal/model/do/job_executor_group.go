// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// JobExecutorGroup is the golang structure of table job_executor_group for DAO operations like Where/Data.
type JobExecutorGroup struct {
	g.Meta           `orm:"table:job_executor_group, do:true"`
	Id               any         //
	TenantId         any         //
	Code             any         //
	Name             any         //
	Description      any         //
	RouteStrategy    any         //
	BlockStrategy    any         //
	MaxConcurrency   any         //
	Status           any         //
	CreatedBy        any         //
	UpdatedBy        any         //
	DeletedBy        any         //
	CreatedAt        *gtime.Time //
	UpdatedAt        *gtime.Time //
	DeletedAt        *gtime.Time //
	TrustedExecution any         //
}
