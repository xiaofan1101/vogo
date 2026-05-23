// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// AppConfigDao is the data access object for the table app_config.
type AppConfigDao struct {
	table    string             // table is the underlying table name of the DAO.
	group    string             // group is the database configuration group name of the current DAO.
	columns  AppConfigColumns   // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler // handlers for customized model modification.
}

// AppConfigColumns defines and stores column names for the table app_config.
type AppConfigColumns struct {
	Id          string //
	ConfigKey   string //
	ConfigValue string //
	ValueType   string //
	Status      string //
	Sort        string //
	Remark      string //
	CreatedBy   string //
	UpdatedBy   string //
	DeletedBy   string //
	CreatedAt   string //
	UpdatedAt   string //
	DeletedAt   string //
}

// appConfigColumns holds the columns for the table app_config.
var appConfigColumns = AppConfigColumns{
	Id:          "id",
	ConfigKey:   "config_key",
	ConfigValue: "config_value",
	ValueType:   "value_type",
	Status:      "status",
	Sort:        "sort",
	Remark:      "remark",
	CreatedBy:   "created_by",
	UpdatedBy:   "updated_by",
	DeletedBy:   "deleted_by",
	CreatedAt:   "created_at",
	UpdatedAt:   "updated_at",
	DeletedAt:   "deleted_at",
}

// NewAppConfigDao creates and returns a new DAO object for table data access.
func NewAppConfigDao(handlers ...gdb.ModelHandler) *AppConfigDao {
	return &AppConfigDao{
		group:    "default",
		table:    "app_config",
		columns:  appConfigColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *AppConfigDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *AppConfigDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *AppConfigDao) Columns() AppConfigColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *AppConfigDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *AppConfigDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *AppConfigDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
