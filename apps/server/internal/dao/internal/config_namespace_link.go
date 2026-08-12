// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// ConfigNamespaceLinkDao is the data access object for the table config_namespace_link.
type ConfigNamespaceLinkDao struct {
	table    string                     // table is the underlying table name of the DAO.
	group    string                     // group is the database configuration group name of the current DAO.
	columns  ConfigNamespaceLinkColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler         // handlers for customized model modification.
}

// ConfigNamespaceLinkColumns defines and stores column names for the table config_namespace_link.
type ConfigNamespaceLinkColumns struct {
	Id                string //
	TenantId          string //
	TargetClusterId   string //
	SourceNamespaceId string //
	NamespaceName     string //
	Status            string //
	CreatedBy         string //
	UpdatedBy         string //
	DeletedBy         string //
	CreatedAt         string //
	UpdatedAt         string //
	DeletedAt         string //
}

// configNamespaceLinkColumns holds the columns for the table config_namespace_link.
var configNamespaceLinkColumns = ConfigNamespaceLinkColumns{
	Id:                "id",
	TenantId:          "tenant_id",
	TargetClusterId:   "target_cluster_id",
	SourceNamespaceId: "source_namespace_id",
	NamespaceName:     "namespace_name",
	Status:            "status",
	CreatedBy:         "created_by",
	UpdatedBy:         "updated_by",
	DeletedBy:         "deleted_by",
	CreatedAt:         "created_at",
	UpdatedAt:         "updated_at",
	DeletedAt:         "deleted_at",
}

// NewConfigNamespaceLinkDao creates and returns a new DAO object for table data access.
func NewConfigNamespaceLinkDao(handlers ...gdb.ModelHandler) *ConfigNamespaceLinkDao {
	return &ConfigNamespaceLinkDao{
		group:    "default",
		table:    "config_namespace_link",
		columns:  configNamespaceLinkColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *ConfigNamespaceLinkDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *ConfigNamespaceLinkDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *ConfigNamespaceLinkDao) Columns() ConfigNamespaceLinkColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *ConfigNamespaceLinkDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *ConfigNamespaceLinkDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *ConfigNamespaceLinkDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
