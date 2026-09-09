// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// TenantMemberOauthRevokeTaskDao is the data access object for the table tenant_member_oauth_revoke_task.
type TenantMemberOauthRevokeTaskDao struct {
	table    string                             // table is the underlying table name of the DAO.
	group    string                             // group is the database configuration group name of the current DAO.
	columns  TenantMemberOauthRevokeTaskColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler                 // handlers for customized model modification.
}

// TenantMemberOauthRevokeTaskColumns defines and stores column names for the table tenant_member_oauth_revoke_task.
type TenantMemberOauthRevokeTaskColumns struct {
	Id               string //
	TenantId         string // 可信租户；ORM 显式携带并使用事务 RLS
	IdentityId       string //
	GrantId          string //
	ProviderId       string //
	Generation       string //
	IdempotencyKey   string //
	Status           string //
	CredentialCipher string //
	Attempts         string //
	NextAttemptAt    string //
	LeaseUntil       string //
	LastErrorCode    string //
	CreatedAt        string //
	UpdatedAt        string //
}

// tenantMemberOauthRevokeTaskColumns holds the columns for the table tenant_member_oauth_revoke_task.
var tenantMemberOauthRevokeTaskColumns = TenantMemberOauthRevokeTaskColumns{
	Id:               "id",
	TenantId:         "tenant_id",
	IdentityId:       "identity_id",
	GrantId:          "grant_id",
	ProviderId:       "provider_id",
	Generation:       "generation",
	IdempotencyKey:   "idempotency_key",
	Status:           "status",
	CredentialCipher: "credential_cipher",
	Attempts:         "attempts",
	NextAttemptAt:    "next_attempt_at",
	LeaseUntil:       "lease_until",
	LastErrorCode:    "last_error_code",
	CreatedAt:        "created_at",
	UpdatedAt:        "updated_at",
}

// NewTenantMemberOauthRevokeTaskDao creates and returns a new DAO object for table data access.
func NewTenantMemberOauthRevokeTaskDao(handlers ...gdb.ModelHandler) *TenantMemberOauthRevokeTaskDao {
	return &TenantMemberOauthRevokeTaskDao{
		group:    "default",
		table:    "tenant_member_oauth_revoke_task",
		columns:  tenantMemberOauthRevokeTaskColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *TenantMemberOauthRevokeTaskDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *TenantMemberOauthRevokeTaskDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *TenantMemberOauthRevokeTaskDao) Columns() TenantMemberOauthRevokeTaskColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *TenantMemberOauthRevokeTaskDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *TenantMemberOauthRevokeTaskDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *TenantMemberOauthRevokeTaskDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
