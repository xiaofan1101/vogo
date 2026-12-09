// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"
)

// JobExecution is the golang structure for table job_execution.
type JobExecution struct {
	Id                      int64       `json:"id"                        orm:"id"                        description:""`
	TenantId                string      `json:"tenant_id"                 orm:"tenant_id"                 description:""`
	JobId                   int64       `json:"job_id"                    orm:"job_id"                    description:""`
	RuntimeEnvironmentId    int64       `json:"runtime_environment_id"    orm:"runtime_environment_id"    description:""`
	ParentExecutionId       int64       `json:"parent_execution_id"       orm:"parent_execution_id"       description:""`
	JobCode                 string      `json:"job_code"                  orm:"job_code"                  description:""`
	JobName                 string      `json:"job_name"                  orm:"job_name"                  description:""`
	TriggerType             string      `json:"trigger_type"              orm:"trigger_type"              description:""`
	TriggerKey              string      `json:"trigger_key"               orm:"trigger_key"               description:""`
	Status                  string      `json:"status"                    orm:"status"                    description:""`
	DefinitionSnapshot      *gjson.Json `json:"definition_snapshot"       orm:"definition_snapshot"       description:""`
	TriggerParams           *gjson.Json `json:"trigger_params"            orm:"trigger_params"            description:""`
	Result                  *gjson.Json `json:"result"                    orm:"result"                    description:""`
	ErrorMessage            string      `json:"error_message"             orm:"error_message"             description:""`
	Progress                int         `json:"progress"                  orm:"progress"                  description:""`
	TotalShards             int         `json:"total_shards"              orm:"total_shards"              description:""`
	SuccessShards           int         `json:"success_shards"            orm:"success_shards"            description:""`
	FailedShards            int         `json:"failed_shards"             orm:"failed_shards"             description:""`
	ScheduledAt             *gtime.Time `json:"scheduled_at"              orm:"scheduled_at"              description:""`
	TriggeredAt             *gtime.Time `json:"triggered_at"              orm:"triggered_at"              description:""`
	StartedAt               *gtime.Time `json:"started_at"                orm:"started_at"                description:""`
	FinishedAt              *gtime.Time `json:"finished_at"               orm:"finished_at"               description:""`
	TimeoutAt               *gtime.Time `json:"timeout_at"                orm:"timeout_at"                description:""`
	RequestedBy             int64       `json:"requested_by"              orm:"requested_by"              description:""`
	ScriptDependentsAllowed bool        `json:"script_dependents_allowed" orm:"script_dependents_allowed" description:""`
	CancelRequestedAt       *gtime.Time `json:"cancel_requested_at"       orm:"cancel_requested_at"       description:""`
	TraceId                 string      `json:"trace_id"                  orm:"trace_id"                  description:""`
	CreatedBy               int64       `json:"created_by"                orm:"created_by"                description:""`
	UpdatedBy               int64       `json:"updated_by"                orm:"updated_by"                description:""`
	DeletedBy               int64       `json:"deleted_by"                orm:"deleted_by"                description:""`
	CreatedAt               *gtime.Time `json:"created_at"                orm:"created_at"                description:""`
	UpdatedAt               *gtime.Time `json:"updated_at"                orm:"updated_at"                description:""`
	DeletedAt               *gtime.Time `json:"deleted_at"                orm:"deleted_at"                description:""`
}
