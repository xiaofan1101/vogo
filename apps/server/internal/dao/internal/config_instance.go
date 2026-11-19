// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// ConfigInstanceDao is the data access object for the table config_instance.
type ConfigInstanceDao struct {
	table    string                // table is the underlying table name of the DAO.
	group    string                // group is the database configuration group name of the current DAO.
	columns  ConfigInstanceColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler    // handlers for customized model modification.
}

// ConfigInstanceColumns defines and stores column names for the table config_instance.
type ConfigInstanceColumns struct {
	Id            string //
	TenantId      string //
	AppId         string //
	EnvironmentId string //
	ClusterName   string //
	DataCenter    string // 实际命中集群的数据中心标识，回退到默认集群时为空
	NamespaceName string //
	KeyId         string //
	ClientIp      string //
	Labels        string //
	ReleaseKey    string //
	LastSeenAt    string //
	CreatedAt     string //
	UpdatedAt     string //
}

// configInstanceColumns holds the columns for the table config_instance.
var configInstanceColumns = ConfigInstanceColumns{
	Id:            "id",
	TenantId:      "tenant_id",
	AppId:         "app_id",
	EnvironmentId: "environment_id",
	ClusterName:   "cluster_name",
	DataCenter:    "data_center",
	NamespaceName: "namespace_name",
	KeyId:         "key_id",
	ClientIp:      "client_ip",
	Labels:        "labels",
	ReleaseKey:    "release_key",
	LastSeenAt:    "last_seen_at",
	CreatedAt:     "created_at",
	UpdatedAt:     "updated_at",
}

// NewConfigInstanceDao creates and returns a new DAO object for table data access.
func NewConfigInstanceDao(handlers ...gdb.ModelHandler) *ConfigInstanceDao {
	return &ConfigInstanceDao{
		group:    "default",
		table:    "config_instance",
		columns:  configInstanceColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *ConfigInstanceDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *ConfigInstanceDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *ConfigInstanceDao) Columns() ConfigInstanceColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *ConfigInstanceDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *ConfigInstanceDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *ConfigInstanceDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
