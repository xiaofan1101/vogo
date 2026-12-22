// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// TenantMemberGroupMenuDao is the data access object for the table tenant_member_group_menu.
type TenantMemberGroupMenuDao struct {
	table    string                       // table is the underlying table name of the DAO.
	group    string                       // group is the database configuration group name of the current DAO.
	columns  TenantMemberGroupMenuColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler           // handlers for customized model modification.
}

// TenantMemberGroupMenuColumns defines and stores column names for the table tenant_member_group_menu.
type TenantMemberGroupMenuColumns struct {
	Id            string //
	TenantId      string //
	GroupId       string //
	MenuId        string //
	CreatedAt     string //
	DeletedBy     string // 执行删除的后台用户 ID
	DeletedAt     string // 软删除时间；NULL 表示有效菜单授权
	DeleteBatchId string // 所属会员菜单删除批次；NULL 表示独立取消授权
}

// tenantMemberGroupMenuColumns holds the columns for the table tenant_member_group_menu.
var tenantMemberGroupMenuColumns = TenantMemberGroupMenuColumns{
	Id:            "id",
	TenantId:      "tenant_id",
	GroupId:       "group_id",
	MenuId:        "menu_id",
	CreatedAt:     "created_at",
	DeletedBy:     "deleted_by",
	DeletedAt:     "deleted_at",
	DeleteBatchId: "delete_batch_id",
}

// NewTenantMemberGroupMenuDao creates and returns a new DAO object for table data access.
func NewTenantMemberGroupMenuDao(handlers ...gdb.ModelHandler) *TenantMemberGroupMenuDao {
	return &TenantMemberGroupMenuDao{
		group:    "default",
		table:    "tenant_member_group_menu",
		columns:  tenantMemberGroupMenuColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *TenantMemberGroupMenuDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *TenantMemberGroupMenuDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *TenantMemberGroupMenuDao) Columns() TenantMemberGroupMenuColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *TenantMemberGroupMenuDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *TenantMemberGroupMenuDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *TenantMemberGroupMenuDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
