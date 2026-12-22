// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// TenantRenewalRecordDao is the data access object for the table tenant_renewal_record.
type TenantRenewalRecordDao struct {
	table    string                     // table is the underlying table name of the DAO.
	group    string                     // group is the database configuration group name of the current DAO.
	columns  TenantRenewalRecordColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler         // handlers for customized model modification.
}

// TenantRenewalRecordColumns defines and stores column names for the table tenant_renewal_record.
type TenantRenewalRecordColumns struct {
	Id          string //
	TenantId    string //
	Source      string // 来源：platform 平台续费、order 续费订单付款
	OrderNo     string // 付款续费的订单号，平台续费为空
	OldExpireAt string // 续费前到期时间
	NewExpireAt string // 续费后到期时间
	OperatorId  string //
	Remark      string //
	CreatedAt   string //
}

// tenantRenewalRecordColumns holds the columns for the table tenant_renewal_record.
var tenantRenewalRecordColumns = TenantRenewalRecordColumns{
	Id:          "id",
	TenantId:    "tenant_id",
	Source:      "source",
	OrderNo:     "order_no",
	OldExpireAt: "old_expire_at",
	NewExpireAt: "new_expire_at",
	OperatorId:  "operator_id",
	Remark:      "remark",
	CreatedAt:   "created_at",
}

// NewTenantRenewalRecordDao creates and returns a new DAO object for table data access.
func NewTenantRenewalRecordDao(handlers ...gdb.ModelHandler) *TenantRenewalRecordDao {
	return &TenantRenewalRecordDao{
		group:    "default",
		table:    "tenant_renewal_record",
		columns:  tenantRenewalRecordColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *TenantRenewalRecordDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *TenantRenewalRecordDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *TenantRenewalRecordDao) Columns() TenantRenewalRecordColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *TenantRenewalRecordDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *TenantRenewalRecordDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *TenantRenewalRecordDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
