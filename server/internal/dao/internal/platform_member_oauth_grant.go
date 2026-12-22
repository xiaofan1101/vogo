// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// PlatformMemberOauthGrantDao is the data access object for the table platform_member_oauth_grant.
type PlatformMemberOauthGrantDao struct {
	table    string                          // table is the underlying table name of the DAO.
	group    string                          // group is the database configuration group name of the current DAO.
	columns  PlatformMemberOauthGrantColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler              // handlers for customized model modification.
}

// PlatformMemberOauthGrantColumns defines and stores column names for the table platform_member_oauth_grant.
type PlatformMemberOauthGrantColumns struct {
	Id                     string //
	AppId                  string //
	AuthorizationNamespace string //
	SubjectHash            string //
	Status                 string //
	Generation             string //
	ActiveReferenceCount   string //
	CredentialCipher       string //
	UpdatedAt              string //
}

// platformMemberOauthGrantColumns holds the columns for the table platform_member_oauth_grant.
var platformMemberOauthGrantColumns = PlatformMemberOauthGrantColumns{
	Id:                     "id",
	AppId:                  "app_id",
	AuthorizationNamespace: "authorization_namespace",
	SubjectHash:            "subject_hash",
	Status:                 "status",
	Generation:             "generation",
	ActiveReferenceCount:   "active_reference_count",
	CredentialCipher:       "credential_cipher",
	UpdatedAt:              "updated_at",
}

// NewPlatformMemberOauthGrantDao creates and returns a new DAO object for table data access.
func NewPlatformMemberOauthGrantDao(handlers ...gdb.ModelHandler) *PlatformMemberOauthGrantDao {
	return &PlatformMemberOauthGrantDao{
		group:    "default",
		table:    "platform_member_oauth_grant",
		columns:  platformMemberOauthGrantColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *PlatformMemberOauthGrantDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *PlatformMemberOauthGrantDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *PlatformMemberOauthGrantDao) Columns() PlatformMemberOauthGrantColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *PlatformMemberOauthGrantDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *PlatformMemberOauthGrantDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *PlatformMemberOauthGrantDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
