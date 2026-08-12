// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"
)

// JobExecutionShard is the golang structure for table job_execution_shard.
type JobExecutionShard struct {
	Id               int64       `json:"id"                 orm:"id"                 description:""`
	TenantId         string      `json:"tenant_id"          orm:"tenant_id"          description:""`
	ExecutionId      int64       `json:"execution_id"       orm:"execution_id"       description:""`
	ShardIndex       int         `json:"shard_index"        orm:"shard_index"        description:""`
	ShardTotal       int         `json:"shard_total"        orm:"shard_total"        description:""`
	ShardParam       *gjson.Json `json:"shard_param"        orm:"shard_param"        description:""`
	PreferredAgentId int64       `json:"preferred_agent_id" orm:"preferred_agent_id" description:""`
	AssignedAgentId  int64       `json:"assigned_agent_id"  orm:"assigned_agent_id"  description:""`
	Status           string      `json:"status"             orm:"status"             description:""`
	CurrentAttempt   int         `json:"current_attempt"    orm:"current_attempt"    description:""`
	Result           *gjson.Json `json:"result"             orm:"result"             description:""`
	ErrorMessage     string      `json:"error_message"      orm:"error_message"      description:""`
	StartedAt        *gtime.Time `json:"started_at"         orm:"started_at"         description:""`
	FinishedAt       *gtime.Time `json:"finished_at"        orm:"finished_at"        description:""`
	CreatedBy        int64       `json:"created_by"         orm:"created_by"         description:""`
	UpdatedBy        int64       `json:"updated_by"         orm:"updated_by"         description:""`
	DeletedBy        int64       `json:"deleted_by"         orm:"deleted_by"         description:""`
	CreatedAt        *gtime.Time `json:"created_at"         orm:"created_at"         description:""`
	UpdatedAt        *gtime.Time `json:"updated_at"         orm:"updated_at"         description:""`
	DeletedAt        *gtime.Time `json:"deleted_at"         orm:"deleted_at"         description:""`
}
