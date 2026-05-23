// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// SysAppDao is the data access object for the table sys_app.
type SysAppDao struct {
	table    string             // table is the underlying table name of the DAO.
	group    string             // group is the database configuration group name of the current DAO.
	columns  SysAppColumns      // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler // handlers for customized model modification.
}

// SysAppColumns defines and stores column names for the table sys_app.
type SysAppColumns struct {
	Id        string //
	TenantId  string //
	Name      string //
	Code      string //
	Type      string //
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

// sysAppColumns holds the columns for the table sys_app.
var sysAppColumns = SysAppColumns{
	Id:        "id",
	TenantId:  "tenant_id",
	Name:      "name",
	Code:      "code",
	Type:      "type",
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

// NewSysAppDao creates and returns a new DAO object for table data access.
func NewSysAppDao(handlers ...gdb.ModelHandler) *SysAppDao {
	return &SysAppDao{
		group:    "default",
		table:    "sys_app",
		columns:  sysAppColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *SysAppDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *SysAppDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *SysAppDao) Columns() SysAppColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *SysAppDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *SysAppDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *SysAppDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
