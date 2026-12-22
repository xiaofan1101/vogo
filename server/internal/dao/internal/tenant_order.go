// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// TenantOrderDao is the data access object for the table tenant_order.
type TenantOrderDao struct {
	table    string             // table is the underlying table name of the DAO.
	group    string             // group is the database configuration group name of the current DAO.
	columns  TenantOrderColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler // handlers for customized model modification.
}

// TenantOrderColumns defines and stores column names for the table tenant_order.
type TenantOrderColumns struct {
	Id          string //
	OrderNo     string //
	TenantId    string //
	PackageId   string //
	Subject     string //
	AmountCents string //
	Currency    string //
	Months      string //
	Status      string // 状态: 1待支付 2已支付 3已关闭
	PayMethod   string //
	PaidAt      string //
	Remark      string //
	CreatedBy   string //
	UpdatedBy   string //
	DeletedBy   string //
	CreatedAt   string //
	UpdatedAt   string //
	DeletedAt   string //
	OrderType   string // 订单类型: platform平台建单 renewal租户续费申请
}

// tenantOrderColumns holds the columns for the table tenant_order.
var tenantOrderColumns = TenantOrderColumns{
	Id:          "id",
	OrderNo:     "order_no",
	TenantId:    "tenant_id",
	PackageId:   "package_id",
	Subject:     "subject",
	AmountCents: "amount_cents",
	Currency:    "currency",
	Months:      "months",
	Status:      "status",
	PayMethod:   "pay_method",
	PaidAt:      "paid_at",
	Remark:      "remark",
	CreatedBy:   "created_by",
	UpdatedBy:   "updated_by",
	DeletedBy:   "deleted_by",
	CreatedAt:   "created_at",
	UpdatedAt:   "updated_at",
	DeletedAt:   "deleted_at",
	OrderType:   "order_type",
}

// NewTenantOrderDao creates and returns a new DAO object for table data access.
func NewTenantOrderDao(handlers ...gdb.ModelHandler) *TenantOrderDao {
	return &TenantOrderDao{
		group:    "default",
		table:    "tenant_order",
		columns:  tenantOrderColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *TenantOrderDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *TenantOrderDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *TenantOrderDao) Columns() TenantOrderColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *TenantOrderDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *TenantOrderDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *TenantOrderDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
