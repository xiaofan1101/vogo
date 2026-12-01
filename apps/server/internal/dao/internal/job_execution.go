// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// JobExecutionDao is the data access object for the table job_execution.
type JobExecutionDao struct {
	table    string              // table is the underlying table name of the DAO.
	group    string              // group is the database configuration group name of the current DAO.
	columns  JobExecutionColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler  // handlers for customized model modification.
}

// JobExecutionColumns defines and stores column names for the table job_execution.
type JobExecutionColumns struct {
	Id                      string //
	TenantId                string //
	JobId                   string //
	RuntimeEnvironmentId    string //
	ParentExecutionId       string //
	JobCode                 string //
	JobName                 string //
	TriggerType             string //
	TriggerKey              string //
	Status                  string //
	DefinitionSnapshot      string //
	TriggerParams           string //
	Result                  string //
	ErrorMessage            string //
	Progress                string //
	TotalShards             string //
	SuccessShards           string //
	FailedShards            string //
	ScheduledAt             string //
	TriggeredAt             string //
	StartedAt               string //
	FinishedAt              string //
	TimeoutAt               string //
	RequestedBy             string //
	TraceId                 string //
	CreatedBy               string //
	UpdatedBy               string //
	DeletedBy               string //
	CreatedAt               string //
	UpdatedAt               string //
	DeletedAt               string //
	ScriptDependentsAllowed string //
	CancelRequestedAt       string //
}

// jobExecutionColumns holds the columns for the table job_execution.
var jobExecutionColumns = JobExecutionColumns{
	Id:                      "id",
	TenantId:                "tenant_id",
	JobId:                   "job_id",
	RuntimeEnvironmentId:    "runtime_environment_id",
	ParentExecutionId:       "parent_execution_id",
	JobCode:                 "job_code",
	JobName:                 "job_name",
	TriggerType:             "trigger_type",
	TriggerKey:              "trigger_key",
	Status:                  "status",
	DefinitionSnapshot:      "definition_snapshot",
	TriggerParams:           "trigger_params",
	Result:                  "result",
	ErrorMessage:            "error_message",
	Progress:                "progress",
	TotalShards:             "total_shards",
	SuccessShards:           "success_shards",
	FailedShards:            "failed_shards",
	ScheduledAt:             "scheduled_at",
	TriggeredAt:             "triggered_at",
	StartedAt:               "started_at",
	FinishedAt:              "finished_at",
	TimeoutAt:               "timeout_at",
	RequestedBy:             "requested_by",
	TraceId:                 "trace_id",
	CreatedBy:               "created_by",
	UpdatedBy:               "updated_by",
	DeletedBy:               "deleted_by",
	CreatedAt:               "created_at",
	UpdatedAt:               "updated_at",
	DeletedAt:               "deleted_at",
	ScriptDependentsAllowed: "script_dependents_allowed",
	CancelRequestedAt:       "cancel_requested_at",
}

// NewJobExecutionDao creates and returns a new DAO object for table data access.
func NewJobExecutionDao(handlers ...gdb.ModelHandler) *JobExecutionDao {
	return &JobExecutionDao{
		group:    "default",
		table:    "job_execution",
		columns:  jobExecutionColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *JobExecutionDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *JobExecutionDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *JobExecutionDao) Columns() JobExecutionColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *JobExecutionDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *JobExecutionDao) Ctx(ctx context.Context) *gdb.Model {
	model := dao.DB().Model(dao.table)
	for _, handler := range dao.handlers {
		model = handler(model)
	}
	return model.Safe().Ctx(ctx)
}

// Transaction wraps the transaction logic using function f.
// It rolls back the transaction and returns the error if function f returns a non-nil error.
// It commits the transaction and returns nil if function f returns nil.
//
// Note: Do not commit or roll back the transaction in function f,
// as it is automatically handled by this function.
func (dao *JobExecutionDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
