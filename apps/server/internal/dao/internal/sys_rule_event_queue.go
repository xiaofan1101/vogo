// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// SysRuleEventQueueDao is the data access object for the table sys_rule_event_queue.
type SysRuleEventQueueDao struct {
	table    string                   // table is the underlying table name of the DAO.
	group    string                   // group is the database configuration group name of the current DAO.
	columns  SysRuleEventQueueColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler       // handlers for customized model modification.
}

// SysRuleEventQueueColumns defines and stores column names for the table sys_rule_event_queue.
type SysRuleEventQueueColumns struct {
	Id          string //
	TenantId    string //
	EventType   string //
	Payload     string //
	Status      string //
	RetryCount  string //
	Error       string //
	ScheduledAt string //
	ProcessedAt string //
	CreatedAt   string //
	UpdatedAt   string //
}

// sysRuleEventQueueColumns holds the columns for the table sys_rule_event_queue.
var sysRuleEventQueueColumns = SysRuleEventQueueColumns{
	Id:          "id",
	TenantId:    "tenant_id",
	EventType:   "event_type",
	Payload:     "payload",
	Status:      "status",
	RetryCount:  "retry_count",
	Error:       "error",
	ScheduledAt: "scheduled_at",
	ProcessedAt: "processed_at",
	CreatedAt:   "created_at",
	UpdatedAt:   "updated_at",
}

// NewSysRuleEventQueueDao creates and returns a new DAO object for table data access.
func NewSysRuleEventQueueDao(handlers ...gdb.ModelHandler) *SysRuleEventQueueDao {
	return &SysRuleEventQueueDao{
		group:    "default",
		table:    "sys_rule_event_queue",
		columns:  sysRuleEventQueueColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *SysRuleEventQueueDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *SysRuleEventQueueDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *SysRuleEventQueueDao) Columns() SysRuleEventQueueColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *SysRuleEventQueueDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *SysRuleEventQueueDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *SysRuleEventQueueDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
