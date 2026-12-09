// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// JobExecution is the golang structure of table job_execution for DAO operations like Where/Data.
type JobExecution struct {
	g.Meta                  `orm:"table:job_execution, do:true"`
	Id                      any         //
	TenantId                any         //
	JobId                   any         //
	RuntimeEnvironmentId    any         //
	ParentExecutionId       any         //
	JobCode                 any         //
	JobName                 any         //
	TriggerType             any         //
	TriggerKey              any         //
	Status                  any         //
	DefinitionSnapshot      *gjson.Json //
	TriggerParams           *gjson.Json //
	Result                  *gjson.Json //
	ErrorMessage            any         //
	Progress                any         //
	TotalShards             any         //
	SuccessShards           any         //
	FailedShards            any         //
	ScheduledAt             *gtime.Time //
	TriggeredAt             *gtime.Time //
	StartedAt               *gtime.Time //
	FinishedAt              *gtime.Time //
	TimeoutAt               *gtime.Time //
	RequestedBy             any         //
	ScriptDependentsAllowed any         //
	CancelRequestedAt       *gtime.Time //
	TraceId                 any         //
	CreatedBy               any         //
	UpdatedBy               any         //
	DeletedBy               any         //
	CreatedAt               *gtime.Time //
	UpdatedAt               *gtime.Time //
	DeletedAt               *gtime.Time //
}
