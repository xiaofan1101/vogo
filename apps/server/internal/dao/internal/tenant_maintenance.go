// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// TenantMaintenanceDao is the data access object for the table tenant_maintenance.
type TenantMaintenanceDao struct {
	table    string                   // table is the underlying table name of the DAO.
	group    string                   // group is the database configuration group name of the current DAO.
	columns  TenantMaintenanceColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler       // handlers for customized model modification.
}

// TenantMaintenanceColumns defines and stores column names for the table tenant_maintenance.
type TenantMaintenanceColumns struct {
	TenantId      string //
	Reason        string // 原因: restore 恢复回原租户/member_restore 从备份恢复会员资料
	TaskId        string // 对应的任务编号（tenant_restore.id 或 tenant_member_restore.id）
	StartedAt     string // 进入维护的时间
	StartedBy     string // 发起恢复的平台用户
	StartedByName string // 发起恢复的平台用户的账号名
}

// tenantMaintenanceColumns holds the columns for the table tenant_maintenance.
var tenantMaintenanceColumns = TenantMaintenanceColumns{
	TenantId:      "tenant_id",
	Reason:        "reason",
	TaskId:        "task_id",
	StartedAt:     "started_at",
	StartedBy:     "started_by",
	StartedByName: "started_by_name",
}

// NewTenantMaintenanceDao creates and returns a new DAO object for table data access.
func NewTenantMaintenanceDao(handlers ...gdb.ModelHandler) *TenantMaintenanceDao {
	return &TenantMaintenanceDao{
		group:    "default",
		table:    "tenant_maintenance",
		columns:  tenantMaintenanceColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *TenantMaintenanceDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *TenantMaintenanceDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *TenantMaintenanceDao) Columns() TenantMaintenanceColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *TenantMaintenanceDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *TenantMaintenanceDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *TenantMaintenanceDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
