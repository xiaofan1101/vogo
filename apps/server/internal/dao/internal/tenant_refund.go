// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// TenantRefundDao is the data access object for the table tenant_refund.
type TenantRefundDao struct {
	table    string              // table is the underlying table name of the DAO.
	group    string              // group is the database configuration group name of the current DAO.
	columns  TenantRefundColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler  // handlers for customized model modification.
}

// TenantRefundColumns defines and stores column names for the table tenant_refund.
type TenantRefundColumns struct {
	Id               string //
	TenantId         string //
	OrderId          string //
	AmountCents      string //
	Status           string // 退款状态: pending/processing/success/closed/abnormal
	Reason           string //
	RefundedAt       string //
	CreatedBy        string //
	CreatedAt        string //
	Provider         string // 退款申请时的支付渠道快照
	ProviderTradeNo  string // 原成功支付的渠道交易号快照
	ProviderRefundNo string // 渠道退款单号
	NextQueryAt      string // 下一次允许查询渠道退款状态的时间
	LastQueryAt      string // 最近一次查询渠道退款状态的时间
	LastErrorCode    string // 最近查询错误分类，不保存渠道原始敏感响应
	UpdatedAt        string //
}

// tenantRefundColumns holds the columns for the table tenant_refund.
var tenantRefundColumns = TenantRefundColumns{
	Id:               "id",
	TenantId:         "tenant_id",
	OrderId:          "order_id",
	AmountCents:      "amount_cents",
	Status:           "status",
	Reason:           "reason",
	RefundedAt:       "refunded_at",
	CreatedBy:        "created_by",
	CreatedAt:        "created_at",
	Provider:         "provider",
	ProviderTradeNo:  "provider_trade_no",
	ProviderRefundNo: "provider_refund_no",
	NextQueryAt:      "next_query_at",
	LastQueryAt:      "last_query_at",
	LastErrorCode:    "last_error_code",
	UpdatedAt:        "updated_at",
}

// NewTenantRefundDao creates and returns a new DAO object for table data access.
func NewTenantRefundDao(handlers ...gdb.ModelHandler) *TenantRefundDao {
	return &TenantRefundDao{
		group:    "default",
		table:    "tenant_refund",
		columns:  tenantRefundColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *TenantRefundDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *TenantRefundDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *TenantRefundDao) Columns() TenantRefundColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *TenantRefundDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *TenantRefundDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *TenantRefundDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
