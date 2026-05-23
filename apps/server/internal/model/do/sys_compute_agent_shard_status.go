// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// SysComputeAgentShardStatus is the golang structure of table sys_compute_agent_shard_status for DAO operations like Where/Data.
type SysComputeAgentShardStatus struct {
	g.Meta        `orm:"table:sys_compute_agent_shard_status, do:true"`
	TenantId      any         //
	TaskId        any         //
	ShardKey      any         //
	AgentId       any         //
	Status        any         //
	ConfigVersion any         //
	Checkpoint    any         //
	LastSeenAt    *gtime.Time //
	UpdatedAt     *gtime.Time //
}
