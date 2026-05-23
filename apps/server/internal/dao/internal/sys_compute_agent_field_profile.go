// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// SysComputeAgentFieldProfileDao is the data access object for the table sys_compute_agent_field_profile.
type SysComputeAgentFieldProfileDao struct {
	table    string                             // table is the underlying table name of the DAO.
	group    string                             // group is the database configuration group name of the current DAO.
	columns  SysComputeAgentFieldProfileColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler                 // handlers for customized model modification.
}

// SysComputeAgentFieldProfileColumns defines and stores column names for the table sys_compute_agent_field_profile.
type SysComputeAgentFieldProfileColumns struct {
	TenantId     string //
	TaskId       string //
	FieldPath    string //
	FieldType    string //
	TypeStats    string //
	SampleValues string //
	Count        string //
	NullCount    string //
	AgentIds     string //
	FirstSeenAt  string //
	LastSeenAt   string //
	UpdatedAt    string //
}

// sysComputeAgentFieldProfileColumns holds the columns for the table sys_compute_agent_field_profile.
var sysComputeAgentFieldProfileColumns = SysComputeAgentFieldProfileColumns{
	TenantId:     "tenant_id",
	TaskId:       "task_id",
	FieldPath:    "field_path",
	FieldType:    "field_type",
	TypeStats:    "type_stats",
	SampleValues: "sample_values",
	Count:        "count",
	NullCount:    "null_count",
	AgentIds:     "agent_ids",
	FirstSeenAt:  "first_seen_at",
	LastSeenAt:   "last_seen_at",
	UpdatedAt:    "updated_at",
}

// NewSysComputeAgentFieldProfileDao creates and returns a new DAO object for table data access.
func NewSysComputeAgentFieldProfileDao(handlers ...gdb.ModelHandler) *SysComputeAgentFieldProfileDao {
	return &SysComputeAgentFieldProfileDao{
		group:    "default",
		table:    "sys_compute_agent_field_profile",
		columns:  sysComputeAgentFieldProfileColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *SysComputeAgentFieldProfileDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *SysComputeAgentFieldProfileDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *SysComputeAgentFieldProfileDao) Columns() SysComputeAgentFieldProfileColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *SysComputeAgentFieldProfileDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *SysComputeAgentFieldProfileDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *SysComputeAgentFieldProfileDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
