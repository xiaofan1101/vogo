// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// SysConfigChangeDao is the data access object for the table sys_config_change.
type SysConfigChangeDao struct {
	table    string                 // table is the underlying table name of the DAO.
	group    string                 // group is the database configuration group name of the current DAO.
	columns  SysConfigChangeColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler     // handlers for customized model modification.
}

// SysConfigChangeColumns defines and stores column names for the table sys_config_change.
type SysConfigChangeColumns struct {
	Id        string //
	TenantId  string //
	ConfigKey string //
	OldValue  string // 修改前的自定义值；NULL 表示修改前使用默认值或平台值
	NewValue  string // 修改后的自定义值；NULL 表示恢复默认
	CreatedBy string //
	CreatedAt string //
}

// sysConfigChangeColumns holds the columns for the table sys_config_change.
var sysConfigChangeColumns = SysConfigChangeColumns{
	Id:        "id",
	TenantId:  "tenant_id",
	ConfigKey: "config_key",
	OldValue:  "old_value",
	NewValue:  "new_value",
	CreatedBy: "created_by",
	CreatedAt: "created_at",
}

// NewSysConfigChangeDao creates and returns a new DAO object for table data access.
func NewSysConfigChangeDao(handlers ...gdb.ModelHandler) *SysConfigChangeDao {
	return &SysConfigChangeDao{
		group:    "default",
		table:    "sys_config_change",
		columns:  sysConfigChangeColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *SysConfigChangeDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *SysConfigChangeDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *SysConfigChangeDao) Columns() SysConfigChangeColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *SysConfigChangeDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *SysConfigChangeDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *SysConfigChangeDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
