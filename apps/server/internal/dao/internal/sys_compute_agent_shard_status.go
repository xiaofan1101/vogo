// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// SysComputeAgentShardStatusDao is the data access object for the table sys_compute_agent_shard_status.
type SysComputeAgentShardStatusDao struct {
	table    string                            // table is the underlying table name of the DAO.
	group    string                            // group is the database configuration group name of the current DAO.
	columns  SysComputeAgentShardStatusColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler                // handlers for customized model modification.
}

// SysComputeAgentShardStatusColumns defines and stores column names for the table sys_compute_agent_shard_status.
type SysComputeAgentShardStatusColumns struct {
	TenantId      string //
	TaskId        string //
	ShardKey      string //
	AgentId       string //
	Status        string //
	ConfigVersion string //
	Checkpoint    string //
	LastSeenAt    string //
	UpdatedAt     string //
}

// sysComputeAgentShardStatusColumns holds the columns for the table sys_compute_agent_shard_status.
var sysComputeAgentShardStatusColumns = SysComputeAgentShardStatusColumns{
	TenantId:      "tenant_id",
	TaskId:        "task_id",
	ShardKey:      "shard_key",
	AgentId:       "agent_id",
	Status:        "status",
	ConfigVersion: "config_version",
	Checkpoint:    "checkpoint",
	LastSeenAt:    "last_seen_at",
	UpdatedAt:     "updated_at",
}

// NewSysComputeAgentShardStatusDao creates and returns a new DAO object for table data access.
func NewSysComputeAgentShardStatusDao(handlers ...gdb.ModelHandler) *SysComputeAgentShardStatusDao {
	return &SysComputeAgentShardStatusDao{
		group:    "default",
		table:    "sys_compute_agent_shard_status",
		columns:  sysComputeAgentShardStatusColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *SysComputeAgentShardStatusDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *SysComputeAgentShardStatusDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *SysComputeAgentShardStatusDao) Columns() SysComputeAgentShardStatusColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *SysComputeAgentShardStatusDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *SysComputeAgentShardStatusDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *SysComputeAgentShardStatusDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
