// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// TenantSubscriptionDao is the data access object for the table tenant_subscription.
type TenantSubscriptionDao struct {
	table    string                    // table is the underlying table name of the DAO.
	group    string                    // group is the database configuration group name of the current DAO.
	columns  TenantSubscriptionColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler        // handlers for customized model modification.
}

// TenantSubscriptionColumns defines and stores column names for the table tenant_subscription.
type TenantSubscriptionColumns struct {
	Id        string //
	TenantId  string //
	PackageId string //
	Status    string //
	StartAt   string //
	ExpireAt  string //
	AutoRenew string //
	Remark    string //
	CreatedBy string //
	UpdatedBy string //
	DeletedBy string //
	CreatedAt string //
	UpdatedAt string //
	DeletedAt string //
}

// tenantSubscriptionColumns holds the columns for the table tenant_subscription.
var tenantSubscriptionColumns = TenantSubscriptionColumns{
	Id:        "id",
	TenantId:  "tenant_id",
	PackageId: "package_id",
	Status:    "status",
	StartAt:   "start_at",
	ExpireAt:  "expire_at",
	AutoRenew: "auto_renew",
	Remark:    "remark",
	CreatedBy: "created_by",
	UpdatedBy: "updated_by",
	DeletedBy: "deleted_by",
	CreatedAt: "created_at",
	UpdatedAt: "updated_at",
	DeletedAt: "deleted_at",
}

// NewTenantSubscriptionDao creates and returns a new DAO object for table data access.
func NewTenantSubscriptionDao(handlers ...gdb.ModelHandler) *TenantSubscriptionDao {
	return &TenantSubscriptionDao{
		group:    "default",
		table:    "tenant_subscription",
		columns:  tenantSubscriptionColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *TenantSubscriptionDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *TenantSubscriptionDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *TenantSubscriptionDao) Columns() TenantSubscriptionColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *TenantSubscriptionDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *TenantSubscriptionDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *TenantSubscriptionDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
