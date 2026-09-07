// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// FlowRuntime is the golang structure of table flow_runtime for DAO operations like Where/Data.
type FlowRuntime struct {
	g.Meta          `orm:"table:flow_runtime, do:true"`
	Id              any         //
	TenantId        any         //
	Enabled         any         //
	MaxActive       any         //
	DefaultDueHours any         //
	ReminderMinutes any         //
	HistoryDays     any         //
	TimeoutEnabled  any         //
	Revision        any         //
	UpdatedBy       any         // 同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联
	UpdatedAt       *gtime.Time //
}
