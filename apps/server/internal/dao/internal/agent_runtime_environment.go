// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// AgentRuntimeEnvironmentDao is the data access object for the table agent_runtime_environment.
type AgentRuntimeEnvironmentDao struct {
	table    string                         // table is the underlying table name of the DAO.
	group    string                         // group is the database configuration group name of the current DAO.
	columns  AgentRuntimeEnvironmentColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler             // handlers for customized model modification.
}

// AgentRuntimeEnvironmentColumns defines and stores column names for the table agent_runtime_environment.
type AgentRuntimeEnvironmentColumns struct {
	Id            string //
	TenantId      string //
	Code          string //
	Name          string //
	Description   string //
	IsDefault     string //
	Status        string //
	CreatedBy     string //
	UpdatedBy     string //
	DeletedBy     string //
	CreatedAt     string //
	UpdatedAt     string //
	DeletedAt     string //
	DeleteBatchId string // 所属主记录删除批次；独立删除为空
}

// agentRuntimeEnvironmentColumns holds the columns for the table agent_runtime_environment.
var agentRuntimeEnvironmentColumns = AgentRuntimeEnvironmentColumns{
	Id:            "id",
	TenantId:      "tenant_id",
	Code:          "code",
	Name:          "name",
	Description:   "description",
	IsDefault:     "is_default",
	Status:        "status",
	CreatedBy:     "created_by",
	UpdatedBy:     "updated_by",
	DeletedBy:     "deleted_by",
	CreatedAt:     "created_at",
	UpdatedAt:     "updated_at",
	DeletedAt:     "deleted_at",
	DeleteBatchId: "delete_batch_id",
}

// NewAgentRuntimeEnvironmentDao creates and returns a new DAO object for table data access.
func NewAgentRuntimeEnvironmentDao(handlers ...gdb.ModelHandler) *AgentRuntimeEnvironmentDao {
	return &AgentRuntimeEnvironmentDao{
		group:    "default",
		table:    "agent_runtime_environment",
		columns:  agentRuntimeEnvironmentColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *AgentRuntimeEnvironmentDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *AgentRuntimeEnvironmentDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *AgentRuntimeEnvironmentDao) Columns() AgentRuntimeEnvironmentColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *AgentRuntimeEnvironmentDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *AgentRuntimeEnvironmentDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *AgentRuntimeEnvironmentDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
