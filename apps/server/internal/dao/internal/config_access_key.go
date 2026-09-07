// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// ConfigAccessKeyDao is the data access object for the table config_access_key.
type ConfigAccessKeyDao struct {
	table    string                 // table is the underlying table name of the DAO.
	group    string                 // group is the database configuration group name of the current DAO.
	columns  ConfigAccessKeyColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler     // handlers for customized model modification.
}

// ConfigAccessKeyColumns defines and stores column names for the table config_access_key.
type ConfigAccessKeyColumns struct {
	Id              string //
	TenantId        string //
	AppId           string //
	EnvironmentId   string //
	KeyId           string //
	Name            string //
	SecretHash      string //
	NamespaceScopes string //
	ApiRoleId       string // 同租户权限引用；角色失效或失联拒绝调用；0 仅用于迁移前旧凭证兼容
	Status          string //
	ExpiresAt       string //
	LastUsedAt      string //
	CreatedBy       string //
	UpdatedBy       string //
	DeletedBy       string //
	CreatedAt       string //
	UpdatedAt       string //
	DeletedAt       string //
}

// configAccessKeyColumns holds the columns for the table config_access_key.
var configAccessKeyColumns = ConfigAccessKeyColumns{
	Id:              "id",
	TenantId:        "tenant_id",
	AppId:           "app_id",
	EnvironmentId:   "environment_id",
	KeyId:           "key_id",
	Name:            "name",
	SecretHash:      "secret_hash",
	NamespaceScopes: "namespace_scopes",
	ApiRoleId:       "api_role_id",
	Status:          "status",
	ExpiresAt:       "expires_at",
	LastUsedAt:      "last_used_at",
	CreatedBy:       "created_by",
	UpdatedBy:       "updated_by",
	DeletedBy:       "deleted_by",
	CreatedAt:       "created_at",
	UpdatedAt:       "updated_at",
	DeletedAt:       "deleted_at",
}

// NewConfigAccessKeyDao creates and returns a new DAO object for table data access.
func NewConfigAccessKeyDao(handlers ...gdb.ModelHandler) *ConfigAccessKeyDao {
	return &ConfigAccessKeyDao{
		group:    "default",
		table:    "config_access_key",
		columns:  configAccessKeyColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *ConfigAccessKeyDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *ConfigAccessKeyDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *ConfigAccessKeyDao) Columns() ConfigAccessKeyColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *ConfigAccessKeyDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *ConfigAccessKeyDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *ConfigAccessKeyDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
