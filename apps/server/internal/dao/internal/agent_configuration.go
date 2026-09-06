// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// AgentConfigurationDao is the data access object for the table agent_configuration.
type AgentConfigurationDao struct {
	table    string                    // table is the underlying table name of the DAO.
	group    string                    // group is the database configuration group name of the current DAO.
	columns  AgentConfigurationColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler        // handlers for customized model modification.
}

// AgentConfigurationColumns defines and stores column names for the table agent_configuration.
type AgentConfigurationColumns struct {
	Id                   string //
	TenantId             string //
	RuntimeEnvironmentId string //
	AgentType            string //
	RouteStrategy        string //
	BlockStrategy        string //
	MaxConcurrency       string //
	TrustedExecution     string //
	Settings             string //
	Revision             string //
	Status               string //
	CreatedBy            string //
	UpdatedBy            string //
	DeletedBy            string //
	CreatedAt            string //
	UpdatedAt            string //
	DeletedAt            string //
	DeleteBatchId        string // 所属主记录删除批次；独立删除为空
}

// agentConfigurationColumns holds the columns for the table agent_configuration.
var agentConfigurationColumns = AgentConfigurationColumns{
	Id:                   "id",
	TenantId:             "tenant_id",
	RuntimeEnvironmentId: "runtime_environment_id",
	AgentType:            "agent_type",
	RouteStrategy:        "route_strategy",
	BlockStrategy:        "block_strategy",
	MaxConcurrency:       "max_concurrency",
	TrustedExecution:     "trusted_execution",
	Settings:             "settings",
	Revision:             "revision",
	Status:               "status",
	CreatedBy:            "created_by",
	UpdatedBy:            "updated_by",
	DeletedBy:            "deleted_by",
	CreatedAt:            "created_at",
	UpdatedAt:            "updated_at",
	DeletedAt:            "deleted_at",
	DeleteBatchId:        "delete_batch_id",
}

// NewAgentConfigurationDao creates and returns a new DAO object for table data access.
func NewAgentConfigurationDao(handlers ...gdb.ModelHandler) *AgentConfigurationDao {
	return &AgentConfigurationDao{
		group:    "default",
		table:    "agent_configuration",
		columns:  agentConfigurationColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *AgentConfigurationDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *AgentConfigurationDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *AgentConfigurationDao) Columns() AgentConfigurationColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *AgentConfigurationDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *AgentConfigurationDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *AgentConfigurationDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
