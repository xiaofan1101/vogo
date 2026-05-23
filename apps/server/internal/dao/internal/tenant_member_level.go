// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// TenantMemberLevelDao is the data access object for the table tenant_member_level.
type TenantMemberLevelDao struct {
	table    string                   // table is the underlying table name of the DAO.
	group    string                   // group is the database configuration group name of the current DAO.
	columns  TenantMemberLevelColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler       // handlers for customized model modification.
}

// TenantMemberLevelColumns defines and stores column names for the table tenant_member_level.
type TenantMemberLevelColumns struct {
	Id        string //
	TenantId  string //
	Name      string //
	Code      string //
	PointsMin string //
	Discount  string //
	Status    string //
	Sort      string //
	Remark    string //
	CreatedBy string //
	UpdatedBy string //
	DeletedBy string //
	CreatedAt string //
	UpdatedAt string //
	DeletedAt string //
}

// tenantMemberLevelColumns holds the columns for the table tenant_member_level.
var tenantMemberLevelColumns = TenantMemberLevelColumns{
	Id:        "id",
	TenantId:  "tenant_id",
	Name:      "name",
	Code:      "code",
	PointsMin: "points_min",
	Discount:  "discount",
	Status:    "status",
	Sort:      "sort",
	Remark:    "remark",
	CreatedBy: "created_by",
	UpdatedBy: "updated_by",
	DeletedBy: "deleted_by",
	CreatedAt: "created_at",
	UpdatedAt: "updated_at",
	DeletedAt: "deleted_at",
}

// NewTenantMemberLevelDao creates and returns a new DAO object for table data access.
func NewTenantMemberLevelDao(handlers ...gdb.ModelHandler) *TenantMemberLevelDao {
	return &TenantMemberLevelDao{
		group:    "default",
		table:    "tenant_member_level",
		columns:  tenantMemberLevelColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *TenantMemberLevelDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *TenantMemberLevelDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *TenantMemberLevelDao) Columns() TenantMemberLevelColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *TenantMemberLevelDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *TenantMemberLevelDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *TenantMemberLevelDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
