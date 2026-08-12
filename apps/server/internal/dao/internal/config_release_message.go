// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// ConfigReleaseMessageDao is the data access object for the table config_release_message.
type ConfigReleaseMessageDao struct {
	table    string                      // table is the underlying table name of the DAO.
	group    string                      // group is the database configuration group name of the current DAO.
	columns  ConfigReleaseMessageColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler          // handlers for customized model modification.
}

// ConfigReleaseMessageColumns defines and stores column names for the table config_release_message.
type ConfigReleaseMessageColumns struct {
	Id            string //
	TenantId      string //
	AppId         string //
	EnvironmentId string //
	ClusterId     string //
	NamespaceId   string //
	NamespaceName string //
	ReleaseId     string //
	CreatedAt     string //
}

// configReleaseMessageColumns holds the columns for the table config_release_message.
var configReleaseMessageColumns = ConfigReleaseMessageColumns{
	Id:            "id",
	TenantId:      "tenant_id",
	AppId:         "app_id",
	EnvironmentId: "environment_id",
	ClusterId:     "cluster_id",
	NamespaceId:   "namespace_id",
	NamespaceName: "namespace_name",
	ReleaseId:     "release_id",
	CreatedAt:     "created_at",
}

// NewConfigReleaseMessageDao creates and returns a new DAO object for table data access.
func NewConfigReleaseMessageDao(handlers ...gdb.ModelHandler) *ConfigReleaseMessageDao {
	return &ConfigReleaseMessageDao{
		group:    "default",
		table:    "config_release_message",
		columns:  configReleaseMessageColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *ConfigReleaseMessageDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *ConfigReleaseMessageDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *ConfigReleaseMessageDao) Columns() ConfigReleaseMessageColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *ConfigReleaseMessageDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *ConfigReleaseMessageDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *ConfigReleaseMessageDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
