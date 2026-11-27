// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// JobExecutionAttemptDao is the data access object for the table job_execution_attempt.
type JobExecutionAttemptDao struct {
	table    string                     // table is the underlying table name of the DAO.
	group    string                     // group is the database configuration group name of the current DAO.
	columns  JobExecutionAttemptColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler         // handlers for customized model modification.
}

// JobExecutionAttemptColumns defines and stores column names for the table job_execution_attempt.
type JobExecutionAttemptColumns struct {
	Id              string //
	TenantId        string //
	ExecutionId     string //
	ShardId         string //
	AttemptNo       string //
	AgentId         string //
	RetryOf         string //
	Status          string //
	AvailableAt     string //
	LeaseToken      string // 数据库单调递增 fencing token；Agent 协议以 opaque string 传输
	LeaseExpiresAt  string //
	DispatchedAt    string //
	AcknowledgedAt  string //
	StartedAt       string //
	LastHeartbeatAt string //
	FinishedAt      string //
	ExitCode        string //
	Retryable       string //
	Result          string //
	ErrorMessage    string //
	CreatedBy       string //
	UpdatedBy       string //
	DeletedBy       string //
	CreatedAt       string //
	UpdatedAt       string //
	DeletedAt       string //
	LogBytes        string // 已写入日志的累计计费字节（内容字节加每块固定开销），达到上限后不再写入
}

// jobExecutionAttemptColumns holds the columns for the table job_execution_attempt.
var jobExecutionAttemptColumns = JobExecutionAttemptColumns{
	Id:              "id",
	TenantId:        "tenant_id",
	ExecutionId:     "execution_id",
	ShardId:         "shard_id",
	AttemptNo:       "attempt_no",
	AgentId:         "agent_id",
	RetryOf:         "retry_of",
	Status:          "status",
	AvailableAt:     "available_at",
	LeaseToken:      "lease_token",
	LeaseExpiresAt:  "lease_expires_at",
	DispatchedAt:    "dispatched_at",
	AcknowledgedAt:  "acknowledged_at",
	StartedAt:       "started_at",
	LastHeartbeatAt: "last_heartbeat_at",
	FinishedAt:      "finished_at",
	ExitCode:        "exit_code",
	Retryable:       "retryable",
	Result:          "result",
	ErrorMessage:    "error_message",
	CreatedBy:       "created_by",
	UpdatedBy:       "updated_by",
	DeletedBy:       "deleted_by",
	CreatedAt:       "created_at",
	UpdatedAt:       "updated_at",
	DeletedAt:       "deleted_at",
	LogBytes:        "log_bytes",
}

// NewJobExecutionAttemptDao creates and returns a new DAO object for table data access.
func NewJobExecutionAttemptDao(handlers ...gdb.ModelHandler) *JobExecutionAttemptDao {
	return &JobExecutionAttemptDao{
		group:    "default",
		table:    "job_execution_attempt",
		columns:  jobExecutionAttemptColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *JobExecutionAttemptDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *JobExecutionAttemptDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *JobExecutionAttemptDao) Columns() JobExecutionAttemptColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *JobExecutionAttemptDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *JobExecutionAttemptDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *JobExecutionAttemptDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
