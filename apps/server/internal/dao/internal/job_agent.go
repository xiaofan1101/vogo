// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// JobAgentDao is the data access object for the table job_agent.
type JobAgentDao struct {
	table    string             // table is the underlying table name of the DAO.
	group    string             // group is the database configuration group name of the current DAO.
	columns  JobAgentColumns    // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler // handlers for customized model modification.
}

// JobAgentColumns defines and stores column names for the table job_agent.
type JobAgentColumns struct {
	Id                  string //
	TenantId            string //
	ExecutorGroupId     string //
	AgentId             string //
	Name                string //
	TokenId             string //
	SecretHash          string //
	Hostname            string //
	Ip                  string //
	Version             string //
	Os                  string //
	Arch                string //
	Labels              string //
	Capabilities        string //
	TotalSlots          string //
	AvailableSlots      string //
	Status              string //
	RegisteredAt        string //
	LastSeenAt          string //
	CredentialExpiresAt string //
	CreatedBy           string //
	UpdatedBy           string //
	DeletedBy           string //
	CreatedAt           string //
	UpdatedAt           string //
	DeletedAt           string //
}

// jobAgentColumns holds the columns for the table job_agent.
var jobAgentColumns = JobAgentColumns{
	Id:                  "id",
	TenantId:            "tenant_id",
	ExecutorGroupId:     "executor_group_id",
	AgentId:             "agent_id",
	Name:                "name",
	TokenId:             "token_id",
	SecretHash:          "secret_hash",
	Hostname:            "hostname",
	Ip:                  "ip",
	Version:             "version",
	Os:                  "os",
	Arch:                "arch",
	Labels:              "labels",
	Capabilities:        "capabilities",
	TotalSlots:          "total_slots",
	AvailableSlots:      "available_slots",
	Status:              "status",
	RegisteredAt:        "registered_at",
	LastSeenAt:          "last_seen_at",
	CredentialExpiresAt: "credential_expires_at",
	CreatedBy:           "created_by",
	UpdatedBy:           "updated_by",
	DeletedBy:           "deleted_by",
	CreatedAt:           "created_at",
	UpdatedAt:           "updated_at",
	DeletedAt:           "deleted_at",
}

// NewJobAgentDao creates and returns a new DAO object for table data access.
func NewJobAgentDao(handlers ...gdb.ModelHandler) *JobAgentDao {
	return &JobAgentDao{
		group:    "default",
		table:    "job_agent",
		columns:  jobAgentColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *JobAgentDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *JobAgentDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *JobAgentDao) Columns() JobAgentColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *JobAgentDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *JobAgentDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *JobAgentDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
