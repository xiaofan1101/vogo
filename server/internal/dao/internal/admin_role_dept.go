// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// AdminRoleDeptDao is the data access object for the table admin_role_dept.
type AdminRoleDeptDao struct {
	table    string               // table is the underlying table name of the DAO.
	group    string               // group is the database configuration group name of the current DAO.
	columns  AdminRoleDeptColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler   // handlers for customized model modification.
}

// AdminRoleDeptColumns defines and stores column names for the table admin_role_dept.
type AdminRoleDeptColumns struct {
	Id            string //
	TenantId      string //
	RoleId        string //
	DeptId        string //
	CreatedBy     string //
	CreatedAt     string //
	DeletedBy     string // 执行删除的后台用户 ID
	DeletedAt     string // 软删除时间；NULL 表示有效关联
	DeleteBatchId string // 当前软删除所属批次；仅恢复同一主记录删除带走的关联，NULL 表示活动记录或独立解绑
}

// adminRoleDeptColumns holds the columns for the table admin_role_dept.
var adminRoleDeptColumns = AdminRoleDeptColumns{
	Id:            "id",
	TenantId:      "tenant_id",
	RoleId:        "role_id",
	DeptId:        "dept_id",
	CreatedBy:     "created_by",
	CreatedAt:     "created_at",
	DeletedBy:     "deleted_by",
	DeletedAt:     "deleted_at",
	DeleteBatchId: "delete_batch_id",
}

// NewAdminRoleDeptDao creates and returns a new DAO object for table data access.
func NewAdminRoleDeptDao(handlers ...gdb.ModelHandler) *AdminRoleDeptDao {
	return &AdminRoleDeptDao{
		group:    "default",
		table:    "admin_role_dept",
		columns:  adminRoleDeptColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *AdminRoleDeptDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *AdminRoleDeptDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *AdminRoleDeptDao) Columns() AdminRoleDeptColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *AdminRoleDeptDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *AdminRoleDeptDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *AdminRoleDeptDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
