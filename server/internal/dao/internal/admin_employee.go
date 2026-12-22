// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// AdminEmployeeDao is the data access object for the table admin_employee.
type AdminEmployeeDao struct {
	table    string               // table is the underlying table name of the DAO.
	group    string               // group is the database configuration group name of the current DAO.
	columns  AdminEmployeeColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler   // handlers for customized model modification.
}

// AdminEmployeeColumns defines and stores column names for the table admin_employee.
type AdminEmployeeColumns struct {
	Id                string // 员工主键
	TenantId          string // 可信租户标识，强制 RLS 隔离
	PrimaryIdentityId string // 资料主身份，同租户外部身份强关系；本地维护人员为 NULL
	UserId            string // 可选的同租户后台账号；软删除保留，硬删除时目录人员解除关联、本地人员随账号移除
	PrimaryDeptId     string // 员工主部门，0 表示待确认，不直接授予数据权限
	PrimaryMode       string // 主部门依据：pending/single/upstream/manual
	MergedIntoId      string // 显式关联后的目标员工 ID，0 表示当前主记录
	Version           string // 同步及人工调整的乐观锁版本
	CreatedBy         string // 创建人
	UpdatedBy         string // 最后操作人
	CreatedAt         string // 创建时间
	UpdatedAt         string // 更新时间
}

// adminEmployeeColumns holds the columns for the table admin_employee.
var adminEmployeeColumns = AdminEmployeeColumns{
	Id:                "id",
	TenantId:          "tenant_id",
	PrimaryIdentityId: "primary_identity_id",
	UserId:            "user_id",
	PrimaryDeptId:     "primary_dept_id",
	PrimaryMode:       "primary_mode",
	MergedIntoId:      "merged_into_id",
	Version:           "version",
	CreatedBy:         "created_by",
	UpdatedBy:         "updated_by",
	CreatedAt:         "created_at",
	UpdatedAt:         "updated_at",
}

// NewAdminEmployeeDao creates and returns a new DAO object for table data access.
func NewAdminEmployeeDao(handlers ...gdb.ModelHandler) *AdminEmployeeDao {
	return &AdminEmployeeDao{
		group:    "default",
		table:    "admin_employee",
		columns:  adminEmployeeColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *AdminEmployeeDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *AdminEmployeeDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *AdminEmployeeDao) Columns() AdminEmployeeColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *AdminEmployeeDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *AdminEmployeeDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *AdminEmployeeDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
