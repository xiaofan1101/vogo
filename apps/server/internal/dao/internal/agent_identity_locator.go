// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// AgentIdentityLocatorDao is the data access object for the table agent_identity_locator.
type AgentIdentityLocatorDao struct {
	table    string                      // table is the underlying table name of the DAO.
	group    string                      // group is the database configuration group name of the current DAO.
	columns  AgentIdentityLocatorColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler          // handlers for customized model modification.
}

// AgentIdentityLocatorColumns defines and stores column names for the table agent_identity_locator.
type AgentIdentityLocatorColumns struct {
	TokenId              string //
	TenantId             string //
	RuntimeEnvironmentId string //
	NodeId               string //
	AgentType            string //
	Status               string //
	CreatedAt            string //
	UpdatedAt            string //
}

// agentIdentityLocatorColumns holds the columns for the table agent_identity_locator.
var agentIdentityLocatorColumns = AgentIdentityLocatorColumns{
	TokenId:              "token_id",
	TenantId:             "tenant_id",
	RuntimeEnvironmentId: "runtime_environment_id",
	NodeId:               "node_id",
	AgentType:            "agent_type",
	Status:               "status",
	CreatedAt:            "created_at",
	UpdatedAt:            "updated_at",
}

// NewAgentIdentityLocatorDao creates and returns a new DAO object for table data access.
func NewAgentIdentityLocatorDao(handlers ...gdb.ModelHandler) *AgentIdentityLocatorDao {
	return &AgentIdentityLocatorDao{
		group:    "default",
		table:    "agent_identity_locator",
		columns:  agentIdentityLocatorColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *AgentIdentityLocatorDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *AgentIdentityLocatorDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *AgentIdentityLocatorDao) Columns() AgentIdentityLocatorColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *AgentIdentityLocatorDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *AgentIdentityLocatorDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *AgentIdentityLocatorDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
