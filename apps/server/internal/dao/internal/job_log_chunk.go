// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// JobLogChunkDao is the data access object for the table job_log_chunk.
type JobLogChunkDao struct {
	table    string             // table is the underlying table name of the DAO.
	group    string             // group is the database configuration group name of the current DAO.
	columns  JobLogChunkColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler // handlers for customized model modification.
}

// JobLogChunkColumns defines and stores column names for the table job_log_chunk.
type JobLogChunkColumns struct {
	Id          string //
	TenantId    string //
	ExecutionId string //
	ShardId     string //
	AttemptId   string //
	Seq         string //
	Stream      string //
	Level       string //
	Content     string //
	LoggedAt    string //
	CreatedBy   string //
	UpdatedBy   string //
	DeletedBy   string //
	CreatedAt   string //
	UpdatedAt   string //
	DeletedAt   string //
}

// jobLogChunkColumns holds the columns for the table job_log_chunk.
var jobLogChunkColumns = JobLogChunkColumns{
	Id:          "id",
	TenantId:    "tenant_id",
	ExecutionId: "execution_id",
	ShardId:     "shard_id",
	AttemptId:   "attempt_id",
	Seq:         "seq",
	Stream:      "stream",
	Level:       "level",
	Content:     "content",
	LoggedAt:    "logged_at",
	CreatedBy:   "created_by",
	UpdatedBy:   "updated_by",
	DeletedBy:   "deleted_by",
	CreatedAt:   "created_at",
	UpdatedAt:   "updated_at",
	DeletedAt:   "deleted_at",
}

// NewJobLogChunkDao creates and returns a new DAO object for table data access.
func NewJobLogChunkDao(handlers ...gdb.ModelHandler) *JobLogChunkDao {
	return &JobLogChunkDao{
		group:    "default",
		table:    "job_log_chunk",
		columns:  jobLogChunkColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *JobLogChunkDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *JobLogChunkDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *JobLogChunkDao) Columns() JobLogChunkColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *JobLogChunkDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *JobLogChunkDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *JobLogChunkDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
