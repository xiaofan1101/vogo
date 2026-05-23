// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// SysComputeAgentTaskStatusDao is the data access object for the table sys_compute_agent_task_status.
type SysComputeAgentTaskStatusDao struct {
	table    string                           // table is the underlying table name of the DAO.
	group    string                           // group is the database configuration group name of the current DAO.
	columns  SysComputeAgentTaskStatusColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler               // handlers for customized model modification.
}

// SysComputeAgentTaskStatusColumns defines and stores column names for the table sys_compute_agent_task_status.
type SysComputeAgentTaskStatusColumns struct {
	TenantId      string //
	AgentId       string //
	TaskId        string //
	TaskCode      string //
	SourceType    string //
	Status        string //
	ShardCount    string //
	ConfigVersion string //
	ReadTps       string //
	CleanTps      string //
	OutputTps     string //
	LastSeenAt    string //
	UpdatedAt     string //
}

// sysComputeAgentTaskStatusColumns holds the columns for the table sys_compute_agent_task_status.
var sysComputeAgentTaskStatusColumns = SysComputeAgentTaskStatusColumns{
	TenantId:      "tenant_id",
	AgentId:       "agent_id",
	TaskId:        "task_id",
	TaskCode:      "task_code",
	SourceType:    "source_type",
	Status:        "status",
	ShardCount:    "shard_count",
	ConfigVersion: "config_version",
	ReadTps:       "read_tps",
	CleanTps:      "clean_tps",
	OutputTps:     "output_tps",
	LastSeenAt:    "last_seen_at",
	UpdatedAt:     "updated_at",
}

// NewSysComputeAgentTaskStatusDao creates and returns a new DAO object for table data access.
func NewSysComputeAgentTaskStatusDao(handlers ...gdb.ModelHandler) *SysComputeAgentTaskStatusDao {
	return &SysComputeAgentTaskStatusDao{
		group:    "default",
		table:    "sys_compute_agent_task_status",
		columns:  sysComputeAgentTaskStatusColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *SysComputeAgentTaskStatusDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *SysComputeAgentTaskStatusDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *SysComputeAgentTaskStatusDao) Columns() SysComputeAgentTaskStatusColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *SysComputeAgentTaskStatusDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *SysComputeAgentTaskStatusDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *SysComputeAgentTaskStatusDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
