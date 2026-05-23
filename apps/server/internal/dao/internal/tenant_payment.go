// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// TenantPaymentDao is the data access object for the table tenant_payment.
type TenantPaymentDao struct {
	table    string               // table is the underlying table name of the DAO.
	group    string               // group is the database configuration group name of the current DAO.
	columns  TenantPaymentColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler   // handlers for customized model modification.
}

// TenantPaymentColumns defines and stores column names for the table tenant_payment.
type TenantPaymentColumns struct {
	Id              string //
	TenantId        string //
	OrderId         string //
	Provider        string //
	ProviderTradeNo string //
	CallbackId      string //
	AmountCents     string //
	Status          string //
	RawPayload      string //
	PaidAt          string //
	CreatedAt       string //
}

// tenantPaymentColumns holds the columns for the table tenant_payment.
var tenantPaymentColumns = TenantPaymentColumns{
	Id:              "id",
	TenantId:        "tenant_id",
	OrderId:         "order_id",
	Provider:        "provider",
	ProviderTradeNo: "provider_trade_no",
	CallbackId:      "callback_id",
	AmountCents:     "amount_cents",
	Status:          "status",
	RawPayload:      "raw_payload",
	PaidAt:          "paid_at",
	CreatedAt:       "created_at",
}

// NewTenantPaymentDao creates and returns a new DAO object for table data access.
func NewTenantPaymentDao(handlers ...gdb.ModelHandler) *TenantPaymentDao {
	return &TenantPaymentDao{
		group:    "default",
		table:    "tenant_payment",
		columns:  tenantPaymentColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *TenantPaymentDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *TenantPaymentDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *TenantPaymentDao) Columns() TenantPaymentColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *TenantPaymentDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *TenantPaymentDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *TenantPaymentDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
