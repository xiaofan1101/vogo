// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// TenantMemberOauthProviderDao is the data access object for the table tenant_member_oauth_provider.
type TenantMemberOauthProviderDao struct {
	table    string                           // table is the underlying table name of the DAO.
	group    string                           // group is the database configuration group name of the current DAO.
	columns  TenantMemberOauthProviderColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler               // handlers for customized model modification.
}

// TenantMemberOauthProviderColumns defines and stores column names for the table tenant_member_oauth_provider.
type TenantMemberOauthProviderColumns struct {
	Id                string //
	TenantId          string // 可信租户；ORM 显式携带并使用事务 RLS
	Provider          string //
	Mode              string //
	PlatformAppId     string //
	ClientId          string //
	IdentityNamespace string //
	CredentialsCipher string //
	Status            string //
	Version           string //
	SecurityVersion   string //
	AllowRegistration string //
	IsPrimary         string //
	MigrationUntil    string //
	CreatedAt         string //
	UpdatedAt         string //
}

// tenantMemberOauthProviderColumns holds the columns for the table tenant_member_oauth_provider.
var tenantMemberOauthProviderColumns = TenantMemberOauthProviderColumns{
	Id:                "id",
	TenantId:          "tenant_id",
	Provider:          "provider",
	Mode:              "mode",
	PlatformAppId:     "platform_app_id",
	ClientId:          "client_id",
	IdentityNamespace: "identity_namespace",
	CredentialsCipher: "credentials_cipher",
	Status:            "status",
	Version:           "version",
	SecurityVersion:   "security_version",
	AllowRegistration: "allow_registration",
	IsPrimary:         "is_primary",
	MigrationUntil:    "migration_until",
	CreatedAt:         "created_at",
	UpdatedAt:         "updated_at",
}

// NewTenantMemberOauthProviderDao creates and returns a new DAO object for table data access.
func NewTenantMemberOauthProviderDao(handlers ...gdb.ModelHandler) *TenantMemberOauthProviderDao {
	return &TenantMemberOauthProviderDao{
		group:    "default",
		table:    "tenant_member_oauth_provider",
		columns:  tenantMemberOauthProviderColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *TenantMemberOauthProviderDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *TenantMemberOauthProviderDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *TenantMemberOauthProviderDao) Columns() TenantMemberOauthProviderColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *TenantMemberOauthProviderDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *TenantMemberOauthProviderDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *TenantMemberOauthProviderDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
