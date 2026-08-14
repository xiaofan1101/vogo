// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// JobTriggerIdentityLocatorDao is the data access object for the table job_trigger_identity_locator.
type JobTriggerIdentityLocatorDao struct {
	table    string                           // table is the underlying table name of the DAO.
	group    string                           // group is the database configuration group name of the current DAO.
	columns  JobTriggerIdentityLocatorColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler               // handlers for customized model modification.
}

// JobTriggerIdentityLocatorColumns defines and stores column names for the table job_trigger_identity_locator.
type JobTriggerIdentityLocatorColumns struct {
	TokenId   string //
	TenantId  string //
	JobId     string //
	Status    string //
	CreatedAt string //
	UpdatedAt string //
}

// jobTriggerIdentityLocatorColumns holds the columns for the table job_trigger_identity_locator.
var jobTriggerIdentityLocatorColumns = JobTriggerIdentityLocatorColumns{
	TokenId:   "token_id",
	TenantId:  "tenant_id",
	JobId:     "job_id",
	Status:    "status",
	CreatedAt: "created_at",
	UpdatedAt: "updated_at",
}

// NewJobTriggerIdentityLocatorDao creates and returns a new DAO object for table data access.
func NewJobTriggerIdentityLocatorDao(handlers ...gdb.ModelHandler) *JobTriggerIdentityLocatorDao {
	return &JobTriggerIdentityLocatorDao{
		group:    "default",
		table:    "job_trigger_identity_locator",
		columns:  jobTriggerIdentityLocatorColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *JobTriggerIdentityLocatorDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *JobTriggerIdentityLocatorDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *JobTriggerIdentityLocatorDao) Columns() JobTriggerIdentityLocatorColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *JobTriggerIdentityLocatorDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *JobTriggerIdentityLocatorDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *JobTriggerIdentityLocatorDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
