// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// JobExecutionShardDao is the data access object for the table job_execution_shard.
type JobExecutionShardDao struct {
	table    string                   // table is the underlying table name of the DAO.
	group    string                   // group is the database configuration group name of the current DAO.
	columns  JobExecutionShardColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler       // handlers for customized model modification.
}

// JobExecutionShardColumns defines and stores column names for the table job_execution_shard.
type JobExecutionShardColumns struct {
	Id               string //
	TenantId         string //
	ExecutionId      string //
	ShardIndex       string //
	ShardTotal       string //
	ShardParam       string //
	PreferredAgentId string //
	AssignedAgentId  string //
	Status           string //
	CurrentAttempt   string //
	Result           string //
	ErrorMessage     string //
	StartedAt        string //
	FinishedAt       string //
	CreatedBy        string //
	UpdatedBy        string //
	DeletedBy        string //
	CreatedAt        string //
	UpdatedAt        string //
	DeletedAt        string //
}

// jobExecutionShardColumns holds the columns for the table job_execution_shard.
var jobExecutionShardColumns = JobExecutionShardColumns{
	Id:               "id",
	TenantId:         "tenant_id",
	ExecutionId:      "execution_id",
	ShardIndex:       "shard_index",
	ShardTotal:       "shard_total",
	ShardParam:       "shard_param",
	PreferredAgentId: "preferred_agent_id",
	AssignedAgentId:  "assigned_agent_id",
	Status:           "status",
	CurrentAttempt:   "current_attempt",
	Result:           "result",
	ErrorMessage:     "error_message",
	StartedAt:        "started_at",
	FinishedAt:       "finished_at",
	CreatedBy:        "created_by",
	UpdatedBy:        "updated_by",
	DeletedBy:        "deleted_by",
	CreatedAt:        "created_at",
	UpdatedAt:        "updated_at",
	DeletedAt:        "deleted_at",
}

// NewJobExecutionShardDao creates and returns a new DAO object for table data access.
func NewJobExecutionShardDao(handlers ...gdb.ModelHandler) *JobExecutionShardDao {
	return &JobExecutionShardDao{
		group:    "default",
		table:    "job_execution_shard",
		columns:  jobExecutionShardColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *JobExecutionShardDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *JobExecutionShardDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *JobExecutionShardDao) Columns() JobExecutionShardColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *JobExecutionShardDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *JobExecutionShardDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *JobExecutionShardDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
