// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// TenantQuotaDao is the data access object for the table tenant_quota.
type TenantQuotaDao struct {
	table    string             // table is the underlying table name of the DAO.
	group    string             // group is the database configuration group name of the current DAO.
	columns  TenantQuotaColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler // handlers for customized model modification.
}

// TenantQuotaColumns defines and stores column names for the table tenant_quota.
type TenantQuotaColumns struct {
	Id         string //
	TenantId   string //
	QuotaKey   string // 配额项: max_users/max_storage/rate_limit_scale
	QuotaValue string // 覆盖值：max_users/max_storage 为 0 表示不限制；rate_limit_scale 为后台限流倍率（1-1000，租户额度=每账号额度×倍率）
	Status     string //
	Sort       string //
	Remark     string //
	CreatedBy  string //
	UpdatedBy  string //
	DeletedBy  string //
	CreatedAt  string //
	UpdatedAt  string //
	DeletedAt  string //
}

// tenantQuotaColumns holds the columns for the table tenant_quota.
var tenantQuotaColumns = TenantQuotaColumns{
	Id:         "id",
	TenantId:   "tenant_id",
	QuotaKey:   "quota_key",
	QuotaValue: "quota_value",
	Status:     "status",
	Sort:       "sort",
	Remark:     "remark",
	CreatedBy:  "created_by",
	UpdatedBy:  "updated_by",
	DeletedBy:  "deleted_by",
	CreatedAt:  "created_at",
	UpdatedAt:  "updated_at",
	DeletedAt:  "deleted_at",
}

// NewTenantQuotaDao creates and returns a new DAO object for table data access.
func NewTenantQuotaDao(handlers ...gdb.ModelHandler) *TenantQuotaDao {
	return &TenantQuotaDao{
		group:    "default",
		table:    "tenant_quota",
		columns:  tenantQuotaColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *TenantQuotaDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *TenantQuotaDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *TenantQuotaDao) Columns() TenantQuotaColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *TenantQuotaDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *TenantQuotaDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *TenantQuotaDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
