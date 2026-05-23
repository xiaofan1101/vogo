// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// SysComputeAgentShardStatus is the golang structure for table sys_compute_agent_shard_status.
type SysComputeAgentShardStatus struct {
	TenantId      string      `json:"tenant_id"      orm:"tenant_id"      description:""`
	TaskId        int64       `json:"task_id"        orm:"task_id"        description:""`
	ShardKey      string      `json:"shard_key"      orm:"shard_key"      description:""`
	AgentId       string      `json:"agent_id"       orm:"agent_id"       description:""`
	Status        string      `json:"status"         orm:"status"         description:""`
	ConfigVersion int64       `json:"config_version" orm:"config_version" description:""`
	Checkpoint    string      `json:"checkpoint"     orm:"checkpoint"     description:""`
	LastSeenAt    *gtime.Time `json:"last_seen_at"   orm:"last_seen_at"   description:""`
	UpdatedAt     *gtime.Time `json:"updated_at"     orm:"updated_at"     description:""`
}
