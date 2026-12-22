// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// AdminUserRoleDao is the data access object for the table admin_user_role.
type AdminUserRoleDao struct {
	table    string               // table is the underlying table name of the DAO.
	group    string               // group is the database configuration group name of the current DAO.
	columns  AdminUserRoleColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler   // handlers for customized model modification.
}

// AdminUserRoleColumns defines and stores column names for the table admin_user_role.
type AdminUserRoleColumns struct {
	Id            string //
	TenantId      string //
	UserId        string //
	RoleId        string //
	CreatedAt     string //
	DeletedBy     string // 执行删除的后台用户 ID
	DeletedAt     string // 软删除时间；NULL 表示有效关联
	DeleteBatchId string // 当前软删除所属批次；仅恢复同一主记录删除带走的关联，NULL 表示活动记录或独立解绑
}

// adminUserRoleColumns holds the columns for the table admin_user_role.
var adminUserRoleColumns = AdminUserRoleColumns{
	Id:            "id",
	TenantId:      "tenant_id",
	UserId:        "user_id",
	RoleId:        "role_id",
	CreatedAt:     "created_at",
	DeletedBy:     "deleted_by",
	DeletedAt:     "deleted_at",
	DeleteBatchId: "delete_batch_id",
}

// NewAdminUserRoleDao creates and returns a new DAO object for table data access.
func NewAdminUserRoleDao(handlers ...gdb.ModelHandler) *AdminUserRoleDao {
	return &AdminUserRoleDao{
		group:    "default",
		table:    "admin_user_role",
		columns:  adminUserRoleColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *AdminUserRoleDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *AdminUserRoleDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *AdminUserRoleDao) Columns() AdminUserRoleColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *AdminUserRoleDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *AdminUserRoleDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *AdminUserRoleDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
