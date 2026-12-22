// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// PlatformMemberOauthAppTenantDao is the data access object for the table platform_member_oauth_app_tenant.
type PlatformMemberOauthAppTenantDao struct {
	table    string                              // table is the underlying table name of the DAO.
	group    string                              // group is the database configuration group name of the current DAO.
	columns  PlatformMemberOauthAppTenantColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler                  // handlers for customized model modification.
}

// PlatformMemberOauthAppTenantColumns defines and stores column names for the table platform_member_oauth_app_tenant.
type PlatformMemberOauthAppTenantColumns struct {
	Id        string //
	AppId     string //
	TenantId  string //
	Status    string //
	Version   string //
	CreatedAt string //
}

// platformMemberOauthAppTenantColumns holds the columns for the table platform_member_oauth_app_tenant.
var platformMemberOauthAppTenantColumns = PlatformMemberOauthAppTenantColumns{
	Id:        "id",
	AppId:     "app_id",
	TenantId:  "tenant_id",
	Status:    "status",
	Version:   "version",
	CreatedAt: "created_at",
}

// NewPlatformMemberOauthAppTenantDao creates and returns a new DAO object for table data access.
func NewPlatformMemberOauthAppTenantDao(handlers ...gdb.ModelHandler) *PlatformMemberOauthAppTenantDao {
	return &PlatformMemberOauthAppTenantDao{
		group:    "default",
		table:    "platform_member_oauth_app_tenant",
		columns:  platformMemberOauthAppTenantColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *PlatformMemberOauthAppTenantDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *PlatformMemberOauthAppTenantDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *PlatformMemberOauthAppTenantDao) Columns() PlatformMemberOauthAppTenantColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *PlatformMemberOauthAppTenantDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *PlatformMemberOauthAppTenantDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *PlatformMemberOauthAppTenantDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
