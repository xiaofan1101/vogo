// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// TenantPaymentReconcileDao is the data access object for the table tenant_payment_reconcile.
type TenantPaymentReconcileDao struct {
	table    string                        // table is the underlying table name of the DAO.
	group    string                        // group is the database configuration group name of the current DAO.
	columns  TenantPaymentReconcileColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler            // handlers for customized model modification.
}

// TenantPaymentReconcileColumns defines and stores column names for the table tenant_payment_reconcile.
type TenantPaymentReconcileColumns struct {
	Id              string //
	TenantId        string //
	PaymentId       string //
	OrderId         string //
	Provider        string //
	ProviderTradeNo string //
	Status          string //
	DiffCents       string //
	CheckedAt       string //
	CreatedAt       string //
}

// tenantPaymentReconcileColumns holds the columns for the table tenant_payment_reconcile.
var tenantPaymentReconcileColumns = TenantPaymentReconcileColumns{
	Id:              "id",
	TenantId:        "tenant_id",
	PaymentId:       "payment_id",
	OrderId:         "order_id",
	Provider:        "provider",
	ProviderTradeNo: "provider_trade_no",
	Status:          "status",
	DiffCents:       "diff_cents",
	CheckedAt:       "checked_at",
	CreatedAt:       "created_at",
}

// NewTenantPaymentReconcileDao creates and returns a new DAO object for table data access.
func NewTenantPaymentReconcileDao(handlers ...gdb.ModelHandler) *TenantPaymentReconcileDao {
	return &TenantPaymentReconcileDao{
		group:    "default",
		table:    "tenant_payment_reconcile",
		columns:  tenantPaymentReconcileColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *TenantPaymentReconcileDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *TenantPaymentReconcileDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *TenantPaymentReconcileDao) Columns() TenantPaymentReconcileColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *TenantPaymentReconcileDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *TenantPaymentReconcileDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *TenantPaymentReconcileDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
