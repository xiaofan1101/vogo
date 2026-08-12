// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// JobExecutorGroupDao is the data access object for the table job_executor_group.
type JobExecutorGroupDao struct {
	table    string                  // table is the underlying table name of the DAO.
	group    string                  // group is the database configuration group name of the current DAO.
	columns  JobExecutorGroupColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler      // handlers for customized model modification.
}

// JobExecutorGroupColumns defines and stores column names for the table job_executor_group.
type JobExecutorGroupColumns struct {
	Id               string //
	TenantId         string //
	Code             string //
	Name             string //
	Description      string //
	RouteStrategy    string //
	BlockStrategy    string //
	MaxConcurrency   string //
	Status           string //
	CreatedBy        string //
	UpdatedBy        string //
	DeletedBy        string //
	CreatedAt        string //
	UpdatedAt        string //
	DeletedAt        string //
	TrustedExecution string //
}

// jobExecutorGroupColumns holds the columns for the table job_executor_group.
var jobExecutorGroupColumns = JobExecutorGroupColumns{
	Id:               "id",
	TenantId:         "tenant_id",
	Code:             "code",
	Name:             "name",
	Description:      "description",
	RouteStrategy:    "route_strategy",
	BlockStrategy:    "block_strategy",
	MaxConcurrency:   "max_concurrency",
	Status:           "status",
	CreatedBy:        "created_by",
	UpdatedBy:        "updated_by",
	DeletedBy:        "deleted_by",
	CreatedAt:        "created_at",
	UpdatedAt:        "updated_at",
	DeletedAt:        "deleted_at",
	TrustedExecution: "trusted_execution",
}

// NewJobExecutorGroupDao creates and returns a new DAO object for table data access.
func NewJobExecutorGroupDao(handlers ...gdb.ModelHandler) *JobExecutorGroupDao {
	return &JobExecutorGroupDao{
		group:    "default",
		table:    "job_executor_group",
		columns:  jobExecutorGroupColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *JobExecutorGroupDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *JobExecutorGroupDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *JobExecutorGroupDao) Columns() JobExecutorGroupColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *JobExecutorGroupDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *JobExecutorGroupDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *JobExecutorGroupDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
