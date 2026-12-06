// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// LogForwardCursorDao is the data access object for the table log_forward_cursor.
type LogForwardCursorDao struct {
	table    string                  // table is the underlying table name of the DAO.
	group    string                  // group is the database configuration group name of the current DAO.
	columns  LogForwardCursorColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler      // handlers for customized model modification.
}

// LogForwardCursorColumns defines and stores column names for the table log_forward_cursor.
type LogForwardCursorColumns struct {
	TargetId  string //
	TenantId  string //
	LogType   string //
	LastTime  string //
	LastId    string //
	UpdatedAt string //
}

// logForwardCursorColumns holds the columns for the table log_forward_cursor.
var logForwardCursorColumns = LogForwardCursorColumns{
	TargetId:  "target_id",
	TenantId:  "tenant_id",
	LogType:   "log_type",
	LastTime:  "last_time",
	LastId:    "last_id",
	UpdatedAt: "updated_at",
}

// NewLogForwardCursorDao creates and returns a new DAO object for table data access.
func NewLogForwardCursorDao(handlers ...gdb.ModelHandler) *LogForwardCursorDao {
	return &LogForwardCursorDao{
		group:    "default",
		table:    "log_forward_cursor",
		columns:  logForwardCursorColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *LogForwardCursorDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *LogForwardCursorDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *LogForwardCursorDao) Columns() LogForwardCursorColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *LogForwardCursorDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *LogForwardCursorDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *LogForwardCursorDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
