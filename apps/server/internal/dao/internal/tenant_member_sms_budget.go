// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// TenantMemberSmsBudgetDao is the data access object for the table tenant_member_sms_budget.
type TenantMemberSmsBudgetDao struct {
	table    string                       // table is the underlying table name of the DAO.
	group    string                       // group is the database configuration group name of the current DAO.
	columns  TenantMemberSmsBudgetColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler           // handlers for customized model modification.
}

// TenantMemberSmsBudgetColumns defines and stores column names for the table tenant_member_sms_budget.
type TenantMemberSmsBudgetColumns struct {
	Id            string //
	TenantId      string // 可信租户；ORM 显式携带并使用事务 RLS
	BucketKind    string //
	BucketKeyHash string //
	WindowStart   string //
	ReservedCount string //
	Generation    string //
	LastSentAt    string //
	ExpiresAt     string //
}

// tenantMemberSmsBudgetColumns holds the columns for the table tenant_member_sms_budget.
var tenantMemberSmsBudgetColumns = TenantMemberSmsBudgetColumns{
	Id:            "id",
	TenantId:      "tenant_id",
	BucketKind:    "bucket_kind",
	BucketKeyHash: "bucket_key_hash",
	WindowStart:   "window_start",
	ReservedCount: "reserved_count",
	Generation:    "generation",
	LastSentAt:    "last_sent_at",
	ExpiresAt:     "expires_at",
}

// NewTenantMemberSmsBudgetDao creates and returns a new DAO object for table data access.
func NewTenantMemberSmsBudgetDao(handlers ...gdb.ModelHandler) *TenantMemberSmsBudgetDao {
	return &TenantMemberSmsBudgetDao{
		group:    "default",
		table:    "tenant_member_sms_budget",
		columns:  tenantMemberSmsBudgetColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *TenantMemberSmsBudgetDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *TenantMemberSmsBudgetDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *TenantMemberSmsBudgetDao) Columns() TenantMemberSmsBudgetColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *TenantMemberSmsBudgetDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *TenantMemberSmsBudgetDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *TenantMemberSmsBudgetDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
