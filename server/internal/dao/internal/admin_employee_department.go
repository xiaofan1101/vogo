// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// AdminEmployeeDepartmentDao is the data access object for the table admin_employee_department.
type AdminEmployeeDepartmentDao struct {
	table    string                         // table is the underlying table name of the DAO.
	group    string                         // group is the database configuration group name of the current DAO.
	columns  AdminEmployeeDepartmentColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler             // handlers for customized model modification.
}

// AdminEmployeeDepartmentColumns defines and stores column names for the table admin_employee_department.
type AdminEmployeeDepartmentColumns struct {
	Id             string // 任职关系主键
	TenantId       string // 可信租户标识，强制 RLS 隔离
	EmployeeId     string // 同租户独立员工 ID
	IdentityId     string // 产生本条任职的外部身份 ID
	ExternalDeptId string // 来源稳定部门 ID 或带 LDAP 属性前缀的未解析值
	DeptId         string // 映射到的本地部门 ID，0 表示待映射
	Status         string // 任职状态：active/unresolved/missing
	UpdatedAt      string // 更新时间
}

// adminEmployeeDepartmentColumns holds the columns for the table admin_employee_department.
var adminEmployeeDepartmentColumns = AdminEmployeeDepartmentColumns{
	Id:             "id",
	TenantId:       "tenant_id",
	EmployeeId:     "employee_id",
	IdentityId:     "identity_id",
	ExternalDeptId: "external_dept_id",
	DeptId:         "dept_id",
	Status:         "status",
	UpdatedAt:      "updated_at",
}

// NewAdminEmployeeDepartmentDao creates and returns a new DAO object for table data access.
func NewAdminEmployeeDepartmentDao(handlers ...gdb.ModelHandler) *AdminEmployeeDepartmentDao {
	return &AdminEmployeeDepartmentDao{
		group:    "default",
		table:    "admin_employee_department",
		columns:  adminEmployeeDepartmentColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *AdminEmployeeDepartmentDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *AdminEmployeeDepartmentDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *AdminEmployeeDepartmentDao) Columns() AdminEmployeeDepartmentColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *AdminEmployeeDepartmentDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *AdminEmployeeDepartmentDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *AdminEmployeeDepartmentDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
