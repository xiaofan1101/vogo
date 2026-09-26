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
	g.Meta            `orm:"table:sys_cron, do:true"`
	Id                any         //
	TenantId          any         //
	Name              any         //
	GroupName         any         //
	InvokeTarget      any         //
	CronExpression    any         //
	MisfirePolicy     any         // 错过触发策略: 0忽略，1合并补执行一次
	Concurrent        any         //
	Status            any         //
	Sort              any         //
	Remark            any         //
	CreatedBy         any         //
	UpdatedBy         any         //
	DeletedBy         any         //
	CreatedAt         *gtime.Time //
	UpdatedAt         *gtime.Time //
	DeletedAt         *gtime.Time //
	DefinitionVersion any         // 任务定义版本，配置或启用状态变更后递增
	NextTriggerAt     *gtime.Time // 下一次计划触发时间，持久化调度依据
}
