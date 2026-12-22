// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// PlatformMemberOauthAppDao is the data access object for the table platform_member_oauth_app.
type PlatformMemberOauthAppDao struct {
	table    string                        // table is the underlying table name of the DAO.
	group    string                        // group is the database configuration group name of the current DAO.
	columns  PlatformMemberOauthAppColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler            // handlers for customized model modification.
}

// PlatformMemberOauthAppColumns defines and stores column names for the table platform_member_oauth_app.
type PlatformMemberOauthAppColumns struct {
	Id                string //
	Provider          string //
	Name              string //
	ClientId          string //
	IdentityNamespace string //
	CredentialsCipher string //
	Status            string //
	Version           string //
	SecurityVersion   string //
	CreatedAt         string //
	UpdatedAt         string //
}

// platformMemberOauthAppColumns holds the columns for the table platform_member_oauth_app.
var platformMemberOauthAppColumns = PlatformMemberOauthAppColumns{
	Id:                "id",
	Provider:          "provider",
	Name:              "name",
	ClientId:          "client_id",
	IdentityNamespace: "identity_namespace",
	CredentialsCipher: "credentials_cipher",
	Status:            "status",
	Version:           "version",
	SecurityVersion:   "security_version",
	CreatedAt:         "created_at",
	UpdatedAt:         "updated_at",
}

// NewPlatformMemberOauthAppDao creates and returns a new DAO object for table data access.
func NewPlatformMemberOauthAppDao(handlers ...gdb.ModelHandler) *PlatformMemberOauthAppDao {
	return &PlatformMemberOauthAppDao{
		group:    "default",
		table:    "platform_member_oauth_app",
		columns:  platformMemberOauthAppColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *PlatformMemberOauthAppDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *PlatformMemberOauthAppDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *PlatformMemberOauthAppDao) Columns() PlatformMemberOauthAppColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *PlatformMemberOauthAppDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *PlatformMemberOauthAppDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *PlatformMemberOauthAppDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
