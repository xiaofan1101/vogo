// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// TenantMemberMenuDao is the data access object for the table tenant_member_menu.
type TenantMemberMenuDao struct {
	table    string                  // table is the underlying table name of the DAO.
	group    string                  // group is the database configuration group name of the current DAO.
	columns  TenantMemberMenuColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler      // handlers for customized model modification.
}

// TenantMemberMenuColumns defines and stores column names for the table tenant_member_menu.
type TenantMemberMenuColumns struct {
	Id            string //
	TenantId      string //
	Pid           string //
	Name          string //
	Path          string //
	Icon          string //
	MenuType      string //
	External      string //
	Status        string //
	Sort          string //
	Remark        string //
	CreatedBy     string //
	UpdatedBy     string //
	DeletedBy     string //
	CreatedAt     string //
	UpdatedAt     string //
	DeletedAt     string //
	DeleteBatchId string // 当前会员菜单软删除批次，用于恢复同批次分组授权
}

// tenantMemberMenuColumns holds the columns for the table tenant_member_menu.
var tenantMemberMenuColumns = TenantMemberMenuColumns{
	Id:            "id",
	TenantId:      "tenant_id",
	Pid:           "pid",
	Name:          "name",
	Path:          "path",
	Icon:          "icon",
	MenuType:      "menu_type",
	External:      "external",
	Status:        "status",
	Sort:          "sort",
	Remark:        "remark",
	CreatedBy:     "created_by",
	UpdatedBy:     "updated_by",
	DeletedBy:     "deleted_by",
	CreatedAt:     "created_at",
	UpdatedAt:     "updated_at",
	DeletedAt:     "deleted_at",
	DeleteBatchId: "delete_batch_id",
}

// NewTenantMemberMenuDao creates and returns a new DAO object for table data access.
func NewTenantMemberMenuDao(handlers ...gdb.ModelHandler) *TenantMemberMenuDao {
	return &TenantMemberMenuDao{
		group:    "default",
		table:    "tenant_member_menu",
		columns:  tenantMemberMenuColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *TenantMemberMenuDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *TenantMemberMenuDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *TenantMemberMenuDao) Columns() TenantMemberMenuColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *TenantMemberMenuDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *TenantMemberMenuDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *TenantMemberMenuDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
