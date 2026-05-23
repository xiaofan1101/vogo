// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// TenantSchemaVersionDao is the data access object for the table tenant_schema_version.
type TenantSchemaVersionDao struct {
	table    string                     // table is the underlying table name of the DAO.
	group    string                     // group is the database configuration group name of the current DAO.
	columns  TenantSchemaVersionColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler         // handlers for customized model modification.
}

// TenantSchemaVersionColumns defines and stores column names for the table tenant_schema_version.
type TenantSchemaVersionColumns struct {
	TenantId   string // 租户ID
	SchemaName string // 租户 schema 名称
	Version    string // 已应用的最新租户 schema 迁移版本
	Status     string // 迁移状态: success/failed
	Error      string // 最近一次迁移失败原因
	AppliedAt  string //
	CreatedAt  string //
	UpdatedAt  string //
}

// tenantSchemaVersionColumns holds the columns for the table tenant_schema_version.
var tenantSchemaVersionColumns = TenantSchemaVersionColumns{
	TenantId:   "tenant_id",
	SchemaName: "schema_name",
	Version:    "version",
	Status:     "status",
	Error:      "error",
	AppliedAt:  "applied_at",
	CreatedAt:  "created_at",
	UpdatedAt:  "updated_at",
}

// NewTenantSchemaVersionDao creates and returns a new DAO object for table data access.
func NewTenantSchemaVersionDao(handlers ...gdb.ModelHandler) *TenantSchemaVersionDao {
	return &TenantSchemaVersionDao{
		group:    "default",
		table:    "tenant_schema_version",
		columns:  tenantSchemaVersionColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *TenantSchemaVersionDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *TenantSchemaVersionDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *TenantSchemaVersionDao) Columns() TenantSchemaVersionColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *TenantSchemaVersionDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *TenantSchemaVersionDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *TenantSchemaVersionDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
