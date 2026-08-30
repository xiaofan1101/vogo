// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// AuthSessionVersionDao is the data access object for the table auth_session_version.
type AuthSessionVersionDao struct {
	table    string                    // table is the underlying table name of the DAO.
	group    string                    // group is the database configuration group name of the current DAO.
	columns  AuthSessionVersionColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler        // handlers for customized model modification.
}

// AuthSessionVersionColumns defines and stores column names for the table auth_session_version.
type AuthSessionVersionColumns struct {
	TenantId      string //
	PrincipalType string // 主体类型：admin 后台用户，member 前台会员
	PrincipalId   string //
	Version       string // 单调递增会话版本，JWT 必须与数据库当前值一致
	UpdatedAt     string //
}

// authSessionVersionColumns holds the columns for the table auth_session_version.
var authSessionVersionColumns = AuthSessionVersionColumns{
	TenantId:      "tenant_id",
	PrincipalType: "principal_type",
	PrincipalId:   "principal_id",
	Version:       "version",
	UpdatedAt:     "updated_at",
}

// NewAuthSessionVersionDao creates and returns a new DAO object for table data access.
func NewAuthSessionVersionDao(handlers ...gdb.ModelHandler) *AuthSessionVersionDao {
	return &AuthSessionVersionDao{
		group:    "default",
		table:    "auth_session_version",
		columns:  authSessionVersionColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *AuthSessionVersionDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *AuthSessionVersionDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *AuthSessionVersionDao) Columns() AuthSessionVersionColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *AuthSessionVersionDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *AuthSessionVersionDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *AuthSessionVersionDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
