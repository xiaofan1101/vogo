// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// SmsVariableDao is the data access object for the table sms_variable.
type SmsVariableDao struct {
	table    string             // table is the underlying table name of the DAO.
	group    string             // group is the database configuration group name of the current DAO.
	columns  SmsVariableColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler // handlers for customized model modification.
}

// SmsVariableColumns defines and stores column names for the table sms_variable.
type SmsVariableColumns struct {
	Id        string //
	TenantId  string //
	Code      string //
	Name      string //
	Example   string //
	Status    string //
	Remark    string //
	CreatedBy string //
	UpdatedBy string //
	DeletedBy string //
	CreatedAt string //
	UpdatedAt string //
	DeletedAt string //
}

// smsVariableColumns holds the columns for the table sms_variable.
var smsVariableColumns = SmsVariableColumns{
	Id:        "id",
	TenantId:  "tenant_id",
	Code:      "code",
	Name:      "name",
	Example:   "example",
	Status:    "status",
	Remark:    "remark",
	CreatedBy: "created_by",
	UpdatedBy: "updated_by",
	DeletedBy: "deleted_by",
	CreatedAt: "created_at",
	UpdatedAt: "updated_at",
	DeletedAt: "deleted_at",
}

// NewSmsVariableDao creates and returns a new DAO object for table data access.
func NewSmsVariableDao(handlers ...gdb.ModelHandler) *SmsVariableDao {
	return &SmsVariableDao{
		group:    "default",
		table:    "sms_variable",
		columns:  smsVariableColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *SmsVariableDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *SmsVariableDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *SmsVariableDao) Columns() SmsVariableColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *SmsVariableDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *SmsVariableDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *SmsVariableDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
