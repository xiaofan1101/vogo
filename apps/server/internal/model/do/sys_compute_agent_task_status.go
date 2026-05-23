// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// SysComputeAgentTaskStatus is the golang structure of table sys_compute_agent_task_status for DAO operations like Where/Data.
type SysComputeAgentTaskStatus struct {
	g.Meta        `orm:"table:sys_compute_agent_task_status, do:true"`
	TenantId      any         //
	AgentId       any         //
	TaskId        any         //
	TaskCode      any         //
	SourceType    any         //
	Status        any         //
	ShardCount    any         //
	ConfigVersion any         //
	ReadTps       any         //
	CleanTps      any         //
	OutputTps     any         //
	LastSeenAt    *gtime.Time //
	UpdatedAt     *gtime.Time //
}
