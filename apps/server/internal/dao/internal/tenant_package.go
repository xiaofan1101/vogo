// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// TenantPackageDao is the data access object for the table tenant_package.
type TenantPackageDao struct {
	table    string               // table is the underlying table name of the DAO.
	group    string               // group is the database configuration group name of the current DAO.
	columns  TenantPackageColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler   // handlers for customized model modification.
}

// TenantPackageColumns defines and stores column names for the table tenant_package.
type TenantPackageColumns struct {
	Id                string //
	Name              string //
	Code              string //
	MaxUsers          string // 最大用户数，0=不限
	MaxStorage        string // 最大存储空间(MB)，0=不限
	MenuIds           string // 可用菜单ID列表
	Status            string //
	Sort              string //
	Remark            string //
	CreatedBy         string //
	UpdatedBy         string //
	DeletedBy         string //
	CreatedAt         string //
	UpdatedAt         string //
	DeletedAt         string //
	Version           string // 套餐版本号，菜单或配额变更时递增
	MonthlyPriceCents string // 套餐单月价格，单位分，0=免费或线下定价
	AllowCustomBrand  string // 是否允许租户自定义品牌（系统名称、Logo、主色等），关闭时使用平台品牌
}

// tenantPackageColumns holds the columns for the table tenant_package.
var tenantPackageColumns = TenantPackageColumns{
	Id:                "id",
	Name:              "name",
	Code:              "code",
	MaxUsers:          "max_users",
	MaxStorage:        "max_storage",
	MenuIds:           "menu_ids",
	Status:            "status",
	Sort:              "sort",
	Remark:            "remark",
	CreatedBy:         "created_by",
	UpdatedBy:         "updated_by",
	DeletedBy:         "deleted_by",
	CreatedAt:         "created_at",
	UpdatedAt:         "updated_at",
	DeletedAt:         "deleted_at",
	Version:           "version",
	MonthlyPriceCents: "monthly_price_cents",
	AllowCustomBrand:  "allow_custom_brand",
}

// NewTenantPackageDao creates and returns a new DAO object for table data access.
func NewTenantPackageDao(handlers ...gdb.ModelHandler) *TenantPackageDao {
	return &TenantPackageDao{
		group:    "default",
		table:    "tenant_package",
		columns:  tenantPackageColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *TenantPackageDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *TenantPackageDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *TenantPackageDao) Columns() TenantPackageColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *TenantPackageDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *TenantPackageDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *TenantPackageDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
