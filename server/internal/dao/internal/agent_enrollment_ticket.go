// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// AgentEnrollmentTicketDao is the data access object for the table agent_enrollment_ticket.
type AgentEnrollmentTicketDao struct {
	table    string                       // table is the underlying table name of the DAO.
	group    string                       // group is the database configuration group name of the current DAO.
	columns  AgentEnrollmentTicketColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler           // handlers for customized model modification.
}

// AgentEnrollmentTicketColumns defines and stores column names for the table agent_enrollment_ticket.
type AgentEnrollmentTicketColumns struct {
	Id                   string //
	TenantId             string //
	RuntimeEnvironmentId string //
	ConfigurationId      string //
	TokenHash            string //
	ExpiresAt            string //
	Status               string //
	UsedAt               string //
	UsedMachineId        string //
	UsedAgentId          string //
	CreatedBy            string //
	UpdatedBy            string //
	DeletedBy            string //
	CreatedAt            string //
	UpdatedAt            string //
	DeletedAt            string //
}

// agentEnrollmentTicketColumns holds the columns for the table agent_enrollment_ticket.
var agentEnrollmentTicketColumns = AgentEnrollmentTicketColumns{
	Id:                   "id",
	TenantId:             "tenant_id",
	RuntimeEnvironmentId: "runtime_environment_id",
	ConfigurationId:      "configuration_id",
	TokenHash:            "token_hash",
	ExpiresAt:            "expires_at",
	Status:               "status",
	UsedAt:               "used_at",
	UsedMachineId:        "used_machine_id",
	UsedAgentId:          "used_agent_id",
	CreatedBy:            "created_by",
	UpdatedBy:            "updated_by",
	DeletedBy:            "deleted_by",
	CreatedAt:            "created_at",
	UpdatedAt:            "updated_at",
	DeletedAt:            "deleted_at",
}

// NewAgentEnrollmentTicketDao creates and returns a new DAO object for table data access.
func NewAgentEnrollmentTicketDao(handlers ...gdb.ModelHandler) *AgentEnrollmentTicketDao {
	return &AgentEnrollmentTicketDao{
		group:    "default",
		table:    "agent_enrollment_ticket",
		columns:  agentEnrollmentTicketColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *AgentEnrollmentTicketDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *AgentEnrollmentTicketDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *AgentEnrollmentTicketDao) Columns() AgentEnrollmentTicketColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *AgentEnrollmentTicketDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *AgentEnrollmentTicketDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *AgentEnrollmentTicketDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
