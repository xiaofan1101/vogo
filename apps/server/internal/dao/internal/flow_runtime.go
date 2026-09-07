// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// FlowRuntimeDao is the data access object for the table flow_runtime.
type FlowRuntimeDao struct {
	table    string             // table is the underlying table name of the DAO.
	group    string             // group is the database configuration group name of the current DAO.
	columns  FlowRuntimeColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler // handlers for customized model modification.
}

// FlowRuntimeColumns defines and stores column names for the table flow_runtime.
type FlowRuntimeColumns struct {
	Id              string //
	TenantId        string //
	Enabled         string //
	MaxActive       string //
	DefaultDueHours string //
	ReminderMinutes string //
	HistoryDays     string //
	TimeoutEnabled  string //
	Revision        string //
	UpdatedBy       string // 同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联
	UpdatedAt       string //
}

// flowRuntimeColumns holds the columns for the table flow_runtime.
var flowRuntimeColumns = FlowRuntimeColumns{
	Id:              "id",
	TenantId:        "tenant_id",
	Enabled:         "enabled",
	MaxActive:       "max_active",
	DefaultDueHours: "default_due_hours",
	ReminderMinutes: "reminder_minutes",
	HistoryDays:     "history_days",
	TimeoutEnabled:  "timeout_enabled",
	Revision:        "revision",
	UpdatedBy:       "updated_by",
	UpdatedAt:       "updated_at",
}

// NewFlowRuntimeDao creates and returns a new DAO object for table data access.
func NewFlowRuntimeDao(handlers ...gdb.ModelHandler) *FlowRuntimeDao {
	return &FlowRuntimeDao{
		group:    "default",
		table:    "flow_runtime",
		columns:  flowRuntimeColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *FlowRuntimeDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *FlowRuntimeDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *FlowRuntimeDao) Columns() FlowRuntimeColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *FlowRuntimeDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *FlowRuntimeDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *FlowRuntimeDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
