// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// AgentCertificateAuthorityDao is the data access object for the table agent_certificate_authority.
type AgentCertificateAuthorityDao struct {
	table    string                           // table is the underlying table name of the DAO.
	group    string                           // group is the database configuration group name of the current DAO.
	columns  AgentCertificateAuthorityColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler               // handlers for customized model modification.
}

// AgentCertificateAuthorityColumns defines and stores column names for the table agent_certificate_authority.
type AgentCertificateAuthorityColumns struct {
	Id                   string //
	TenantId             string //
	RuntimeEnvironmentId string //
	Name                 string //
	CertificatePem       string //
	PrivateKeyCiphertext string //
	Fingerprint          string //
	SerialNumber         string //
	NotBefore            string //
	NotAfter             string //
	Status               string //
	CreatedBy            string //
	UpdatedBy            string //
	DeletedBy            string //
	CreatedAt            string //
	UpdatedAt            string //
	DeletedAt            string //
}

// agentCertificateAuthorityColumns holds the columns for the table agent_certificate_authority.
var agentCertificateAuthorityColumns = AgentCertificateAuthorityColumns{
	Id:                   "id",
	TenantId:             "tenant_id",
	RuntimeEnvironmentId: "runtime_environment_id",
	Name:                 "name",
	CertificatePem:       "certificate_pem",
	PrivateKeyCiphertext: "private_key_ciphertext",
	Fingerprint:          "fingerprint",
	SerialNumber:         "serial_number",
	NotBefore:            "not_before",
	NotAfter:             "not_after",
	Status:               "status",
	CreatedBy:            "created_by",
	UpdatedBy:            "updated_by",
	DeletedBy:            "deleted_by",
	CreatedAt:            "created_at",
	UpdatedAt:            "updated_at",
	DeletedAt:            "deleted_at",
}

// NewAgentCertificateAuthorityDao creates and returns a new DAO object for table data access.
func NewAgentCertificateAuthorityDao(handlers ...gdb.ModelHandler) *AgentCertificateAuthorityDao {
	return &AgentCertificateAuthorityDao{
		group:    "default",
		table:    "agent_certificate_authority",
		columns:  agentCertificateAuthorityColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *AgentCertificateAuthorityDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *AgentCertificateAuthorityDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *AgentCertificateAuthorityDao) Columns() AgentCertificateAuthorityColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *AgentCertificateAuthorityDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *AgentCertificateAuthorityDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *AgentCertificateAuthorityDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
