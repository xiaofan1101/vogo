// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// JobExecutionShard is the golang structure of table job_execution_shard for DAO operations like Where/Data.
type JobExecutionShard struct {
	g.Meta           `orm:"table:job_execution_shard, do:true"`
	Id               any         //
	TenantId         any         //
	ExecutionId      any         //
	ShardIndex       any         //
	ShardTotal       any         //
	ShardParam       *gjson.Json //
	PreferredAgentId any         //
	AssignedAgentId  any         //
	Status           any         //
	CurrentAttempt   any         //
	Result           *gjson.Json //
	ErrorMessage     any         //
	StartedAt        *gtime.Time //
	FinishedAt       *gtime.Time //
	CreatedBy        any         //
	UpdatedBy        any         //
	DeletedBy        any         //
	CreatedAt        *gtime.Time //
	UpdatedAt        *gtime.Time //
	DeletedAt        *gtime.Time //
}
