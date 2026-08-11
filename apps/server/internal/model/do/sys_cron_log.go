// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// SysCronLog is the golang structure of table sys_cron_log for DAO operations like Where/Data.
type SysCronLog struct {
	g.Meta       `orm:"table:sys_cron_log, do:true"`
	Id           any         //
	TenantId     any         //
	TaskName     any         //
	InvokeTarget any         //
	Status       any         //
	Error        any         //
	Duration     any         //
	StartedAt    *gtime.Time //
	FinishedAt   *gtime.Time //
	RetryOf      any         //
}
