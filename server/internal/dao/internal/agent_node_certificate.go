// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// AgentNodeCertificateDao is the data access object for the table agent_node_certificate.
type AgentNodeCertificateDao struct {
	table    string                      // table is the underlying table name of the DAO.
	group    string                      // group is the database configuration group name of the current DAO.
	columns  AgentNodeCertificateColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler          // handlers for customized model modification.
}

// AgentNodeCertificateColumns defines and stores column names for the table agent_node_certificate.
type AgentNodeCertificateColumns struct {
	Id                     string //
	TenantId               string //
	RuntimeEnvironmentId   string //
	NodeId                 string //
	CertificateAuthorityId string //
	CertificatePem         string //
	Fingerprint            string //
	SerialNumber           string //
	NotBefore              string //
	NotAfter               string //
	Status                 string //
	RevokedAt              string //
	CreatedBy              string //
	UpdatedBy              string //
	DeletedBy              string //
	CreatedAt              string //
	UpdatedAt              string //
	DeletedAt              string //
}

// agentNodeCertificateColumns holds the columns for the table agent_node_certificate.
var agentNodeCertificateColumns = AgentNodeCertificateColumns{
	Id:                     "id",
	TenantId:               "tenant_id",
	RuntimeEnvironmentId:   "runtime_environment_id",
	NodeId:                 "node_id",
	CertificateAuthorityId: "certificate_authority_id",
	CertificatePem:         "certificate_pem",
	Fingerprint:            "fingerprint",
	SerialNumber:           "serial_number",
	NotBefore:              "not_before",
	NotAfter:               "not_after",
	Status:                 "status",
	RevokedAt:              "revoked_at",
	CreatedBy:              "created_by",
	UpdatedBy:              "updated_by",
	DeletedBy:              "deleted_by",
	CreatedAt:              "created_at",
	UpdatedAt:              "updated_at",
	DeletedAt:              "deleted_at",
}

// NewAgentNodeCertificateDao creates and returns a new DAO object for table data access.
func NewAgentNodeCertificateDao(handlers ...gdb.ModelHandler) *AgentNodeCertificateDao {
	return &AgentNodeCertificateDao{
		group:    "default",
		table:    "agent_node_certificate",
		columns:  agentNodeCertificateColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *AgentNodeCertificateDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *AgentNodeCertificateDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *AgentNodeCertificateDao) Columns() AgentNodeCertificateColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *AgentNodeCertificateDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *AgentNodeCertificateDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *AgentNodeCertificateDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
