// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// SysRuleOutputLogDao is the data access object for the table sys_rule_output_log.
type SysRuleOutputLogDao struct {
	table    string                  // table is the underlying table name of the DAO.
	group    string                  // group is the database configuration group name of the current DAO.
	columns  SysRuleOutputLogColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler      // handlers for customized model modification.
}

// SysRuleOutputLogColumns defines and stores column names for the table sys_rule_output_log.
type SysRuleOutputLogColumns struct {
	Id        string //
	TenantId  string //
	SinkId    string //
	SinkCode  string //
	SinkType  string //
	EventType string //
	Payload   string //
	Status    string //
	Error     string //
	CreatedAt string //
}

// sysRuleOutputLogColumns holds the columns for the table sys_rule_output_log.
var sysRuleOutputLogColumns = SysRuleOutputLogColumns{
	Id:        "id",
	TenantId:  "tenant_id",
	SinkId:    "sink_id",
	SinkCode:  "sink_code",
	SinkType:  "sink_type",
	EventType: "event_type",
	Payload:   "payload",
	Status:    "status",
	Error:     "error",
	CreatedAt: "created_at",
}

// NewSysRuleOutputLogDao creates and returns a new DAO object for table data access.
func NewSysRuleOutputLogDao(handlers ...gdb.ModelHandler) *SysRuleOutputLogDao {
	return &SysRuleOutputLogDao{
		group:    "default",
		table:    "sys_rule_output_log",
		columns:  sysRuleOutputLogColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *SysRuleOutputLogDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *SysRuleOutputLogDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *SysRuleOutputLogDao) Columns() SysRuleOutputLogColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *SysRuleOutputLogDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *SysRuleOutputLogDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *SysRuleOutputLogDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
