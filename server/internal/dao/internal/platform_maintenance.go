// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// PlatformMaintenanceDao is the data access object for the table platform_maintenance.
type PlatformMaintenanceDao struct {
	table    string                     // table is the underlying table name of the DAO.
	group    string                     // group is the database configuration group name of the current DAO.
	columns  PlatformMaintenanceColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler         // handlers for customized model modification.
}

// PlatformMaintenanceColumns defines and stores column names for the table platform_maintenance.
type PlatformMaintenanceColumns struct {
	Id            string // 固定为 true，保证只有一行
	StartedAt     string // 进入维护的时间
	StartedBy     string // 设为维护的平台用户
	StartedByName string // 设为维护的平台用户的账号名
}

// platformMaintenanceColumns holds the columns for the table platform_maintenance.
var platformMaintenanceColumns = PlatformMaintenanceColumns{
	Id:            "id",
	StartedAt:     "started_at",
	StartedBy:     "started_by",
	StartedByName: "started_by_name",
}

// NewPlatformMaintenanceDao creates and returns a new DAO object for table data access.
func NewPlatformMaintenanceDao(handlers ...gdb.ModelHandler) *PlatformMaintenanceDao {
	return &PlatformMaintenanceDao{
		group:    "default",
		table:    "platform_maintenance",
		columns:  platformMaintenanceColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *PlatformMaintenanceDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *PlatformMaintenanceDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *PlatformMaintenanceDao) Columns() PlatformMaintenanceColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *PlatformMaintenanceDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *PlatformMaintenanceDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *PlatformMaintenanceDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
