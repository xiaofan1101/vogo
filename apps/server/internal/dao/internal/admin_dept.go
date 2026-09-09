// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// AdminDeptDao is the data access object for the table admin_dept.
type AdminDeptDao struct {
	table    string             // table is the underlying table name of the DAO.
	group    string             // group is the database configuration group name of the current DAO.
	columns  AdminDeptColumns   // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler // handlers for customized model modification.
}

// AdminDeptColumns defines and stores column names for the table admin_dept.
type AdminDeptColumns struct {
	Id               string //
	TenantId         string //
	IdentitySourceId string // 组织同步来源；0 为手工部门，来源部门禁止手工修改组织归属
	Pid              string // 父级ID
	Level            string // 层级深度
	TreePath         string // 关系路径
	Name             string // 部门名称
	Leader           string // 负责人
	Phone            string // 联系电话
	Email            string // 邮箱
	Status           string //
	Sort             string //
	Remark           string //
	CreatedBy        string //
	UpdatedBy        string //
	DeletedBy        string //
	CreatedAt        string //
	UpdatedAt        string //
	DeletedAt        string //
	DeleteBatchId    string // 当前软删除所属批次；仅恢复同一主记录删除带走的关联，NULL 表示活动记录或独立解绑
}

// adminDeptColumns holds the columns for the table admin_dept.
var adminDeptColumns = AdminDeptColumns{
	Id:               "id",
	TenantId:         "tenant_id",
	IdentitySourceId: "identity_source_id",
	Pid:              "pid",
	Level:            "level",
	TreePath:         "tree_path",
	Name:             "name",
	Leader:           "leader",
	Phone:            "phone",
	Email:            "email",
	Status:           "status",
	Sort:             "sort",
	Remark:           "remark",
	CreatedBy:        "created_by",
	UpdatedBy:        "updated_by",
	DeletedBy:        "deleted_by",
	CreatedAt:        "created_at",
	UpdatedAt:        "updated_at",
	DeletedAt:        "deleted_at",
	DeleteBatchId:    "delete_batch_id",
}

// NewAdminDeptDao creates and returns a new DAO object for table data access.
func NewAdminDeptDao(handlers ...gdb.ModelHandler) *AdminDeptDao {
	return &AdminDeptDao{
		group:    "default",
		table:    "admin_dept",
		columns:  adminDeptColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *AdminDeptDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *AdminDeptDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *AdminDeptDao) Columns() AdminDeptColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *AdminDeptDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *AdminDeptDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *AdminDeptDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
