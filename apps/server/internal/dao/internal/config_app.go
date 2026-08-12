// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// ConfigAppDao is the data access object for the table config_app.
type ConfigAppDao struct {
	table    string             // table is the underlying table name of the DAO.
	group    string             // group is the database configuration group name of the current DAO.
	columns  ConfigAppColumns   // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler // handlers for customized model modification.
}

// ConfigAppColumns defines and stores column names for the table config_app.
type ConfigAppColumns struct {
	Id          string //
	TenantId    string //
	AppId       string //
	Name        string //
	Owner       string //
	Description string //
	Status      string //
	CreatedBy   string //
	UpdatedBy   string //
	DeletedBy   string //
	CreatedAt   string //
	UpdatedAt   string //
	DeletedAt   string //
}

// configAppColumns holds the columns for the table config_app.
var configAppColumns = ConfigAppColumns{
	Id:          "id",
	TenantId:    "tenant_id",
	AppId:       "app_id",
	Name:        "name",
	Owner:       "owner",
	Description: "description",
	Status:      "status",
	CreatedBy:   "created_by",
	UpdatedBy:   "updated_by",
	DeletedBy:   "deleted_by",
	CreatedAt:   "created_at",
	UpdatedAt:   "updated_at",
	DeletedAt:   "deleted_at",
}

// NewConfigAppDao creates and returns a new DAO object for table data access.
func NewConfigAppDao(handlers ...gdb.ModelHandler) *ConfigAppDao {
	return &ConfigAppDao{
		group:    "default",
		table:    "config_app",
		columns:  configAppColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *ConfigAppDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *ConfigAppDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *ConfigAppDao) Columns() ConfigAppColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *ConfigAppDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *ConfigAppDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *ConfigAppDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
