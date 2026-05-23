// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// TenantPackageSyncRecordDao is the data access object for the table tenant_package_sync_record.
type TenantPackageSyncRecordDao struct {
	table    string                         // table is the underlying table name of the DAO.
	group    string                         // group is the database configuration group name of the current DAO.
	columns  TenantPackageSyncRecordColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler             // handlers for customized model modification.
}

// TenantPackageSyncRecordColumns defines and stores column names for the table tenant_package_sync_record.
type TenantPackageSyncRecordColumns struct {
	Id             string //
	PackageId      string //
	PackageVersion string //
	TenantCount    string //
	AddOnly        string //
	OperatorId     string //
	Status         string //
	Error          string //
	CreatedAt      string //
}

// tenantPackageSyncRecordColumns holds the columns for the table tenant_package_sync_record.
var tenantPackageSyncRecordColumns = TenantPackageSyncRecordColumns{
	Id:             "id",
	PackageId:      "package_id",
	PackageVersion: "package_version",
	TenantCount:    "tenant_count",
	AddOnly:        "add_only",
	OperatorId:     "operator_id",
	Status:         "status",
	Error:          "error",
	CreatedAt:      "created_at",
}

// NewTenantPackageSyncRecordDao creates and returns a new DAO object for table data access.
func NewTenantPackageSyncRecordDao(handlers ...gdb.ModelHandler) *TenantPackageSyncRecordDao {
	return &TenantPackageSyncRecordDao{
		group:    "default",
		table:    "tenant_package_sync_record",
		columns:  tenantPackageSyncRecordColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *TenantPackageSyncRecordDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *TenantPackageSyncRecordDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *TenantPackageSyncRecordDao) Columns() TenantPackageSyncRecordColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *TenantPackageSyncRecordDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *TenantPackageSyncRecordDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *TenantPackageSyncRecordDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
