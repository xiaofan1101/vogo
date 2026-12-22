// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// OpenApiAccessLocatorDao is the data access object for the table open_api_access_locator.
type OpenApiAccessLocatorDao struct {
	table    string                      // table is the underlying table name of the DAO.
	group    string                      // group is the database configuration group name of the current DAO.
	columns  OpenApiAccessLocatorColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler          // handlers for customized model modification.
}

// OpenApiAccessLocatorColumns defines and stores column names for the table open_api_access_locator.
type OpenApiAccessLocatorColumns struct {
	KeyId     string //
	Kind      string //
	TenantId  string //
	RecordId  string // kind 指定的同租户主记录强引用；创建删除在同一事务，无外键
	CreatedAt string //
}

// openApiAccessLocatorColumns holds the columns for the table open_api_access_locator.
var openApiAccessLocatorColumns = OpenApiAccessLocatorColumns{
	KeyId:     "key_id",
	Kind:      "kind",
	TenantId:  "tenant_id",
	RecordId:  "record_id",
	CreatedAt: "created_at",
}

// NewOpenApiAccessLocatorDao creates and returns a new DAO object for table data access.
func NewOpenApiAccessLocatorDao(handlers ...gdb.ModelHandler) *OpenApiAccessLocatorDao {
	return &OpenApiAccessLocatorDao{
		group:    "default",
		table:    "open_api_access_locator",
		columns:  openApiAccessLocatorColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *OpenApiAccessLocatorDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *OpenApiAccessLocatorDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *OpenApiAccessLocatorDao) Columns() OpenApiAccessLocatorColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *OpenApiAccessLocatorDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *OpenApiAccessLocatorDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *OpenApiAccessLocatorDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
