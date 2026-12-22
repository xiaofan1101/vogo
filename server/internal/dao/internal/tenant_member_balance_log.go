// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// TenantMemberBalanceLogDao is the data access object for the table tenant_member_balance_log.
type TenantMemberBalanceLogDao struct {
	table    string                        // table is the underlying table name of the DAO.
	group    string                        // group is the database configuration group name of the current DAO.
	columns  TenantMemberBalanceLogColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler            // handlers for customized model modification.
}

// TenantMemberBalanceLogColumns defines and stores column names for the table tenant_member_balance_log.
type TenantMemberBalanceLogColumns struct {
	Id            string //
	TenantId      string //
	MemberId      string //
	ChangeType    string //
	Amount        string //
	BeforeBalance string //
	AfterBalance  string //
	BizNo         string //
	Reason        string //
	CreatedBy     string //
	CreatedAt     string //
}

// tenantMemberBalanceLogColumns holds the columns for the table tenant_member_balance_log.
var tenantMemberBalanceLogColumns = TenantMemberBalanceLogColumns{
	Id:            "id",
	TenantId:      "tenant_id",
	MemberId:      "member_id",
	ChangeType:    "change_type",
	Amount:        "amount",
	BeforeBalance: "before_balance",
	AfterBalance:  "after_balance",
	BizNo:         "biz_no",
	Reason:        "reason",
	CreatedBy:     "created_by",
	CreatedAt:     "created_at",
}

// NewTenantMemberBalanceLogDao creates and returns a new DAO object for table data access.
func NewTenantMemberBalanceLogDao(handlers ...gdb.ModelHandler) *TenantMemberBalanceLogDao {
	return &TenantMemberBalanceLogDao{
		group:    "default",
		table:    "tenant_member_balance_log",
		columns:  tenantMemberBalanceLogColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *TenantMemberBalanceLogDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *TenantMemberBalanceLogDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *TenantMemberBalanceLogDao) Columns() TenantMemberBalanceLogColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *TenantMemberBalanceLogDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *TenantMemberBalanceLogDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *TenantMemberBalanceLogDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
