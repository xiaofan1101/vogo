// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// SysComputeAgentTaskStatus is the golang structure for table sys_compute_agent_task_status.
type SysComputeAgentTaskStatus struct {
	TenantId      string      `json:"tenant_id"      orm:"tenant_id"      description:""`
	AgentId       string      `json:"agent_id"       orm:"agent_id"       description:""`
	TaskId        int64       `json:"task_id"        orm:"task_id"        description:""`
	TaskCode      string      `json:"task_code"      orm:"task_code"      description:""`
	SourceType    string      `json:"source_type"    orm:"source_type"    description:""`
	Status        string      `json:"status"         orm:"status"         description:""`
	ShardCount    int         `json:"shard_count"    orm:"shard_count"    description:""`
	ConfigVersion int64       `json:"config_version" orm:"config_version" description:""`
	ReadTps       float64     `json:"read_tps"       orm:"read_tps"       description:""`
	CleanTps      float64     `json:"clean_tps"      orm:"clean_tps"      description:""`
	OutputTps     float64     `json:"output_tps"     orm:"output_tps"     description:""`
	LastSeenAt    *gtime.Time `json:"last_seen_at"   orm:"last_seen_at"   description:""`
	UpdatedAt     *gtime.Time `json:"updated_at"     orm:"updated_at"     description:""`
}
