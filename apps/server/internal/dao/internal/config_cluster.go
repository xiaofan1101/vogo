// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// ConfigClusterDao is the data access object for the table config_cluster.
type ConfigClusterDao struct {
	table    string               // table is the underlying table name of the DAO.
	group    string               // group is the database configuration group name of the current DAO.
	columns  ConfigClusterColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler   // handlers for customized model modification.
}

// ConfigClusterColumns defines and stores column names for the table config_cluster.
type ConfigClusterColumns struct {
	Id            string //
	TenantId      string //
	EnvironmentId string //
	Code          string //
	Name          string //
	DataCenter    string // 数据中心标识，空值表示默认数据中心
	Status        string //
	Sort          string //
	CreatedBy     string //
	UpdatedBy     string //
	DeletedBy     string //
	CreatedAt     string //
	UpdatedAt     string //
	DeletedAt     string //
}

// configClusterColumns holds the columns for the table config_cluster.
var configClusterColumns = ConfigClusterColumns{
	Id:            "id",
	TenantId:      "tenant_id",
	EnvironmentId: "environment_id",
	Code:          "code",
	Name:          "name",
	DataCenter:    "data_center",
	Status:        "status",
	Sort:          "sort",
	CreatedBy:     "created_by",
	UpdatedBy:     "updated_by",
	DeletedBy:     "deleted_by",
	CreatedAt:     "created_at",
	UpdatedAt:     "updated_at",
	DeletedAt:     "deleted_at",
}

// NewConfigClusterDao creates and returns a new DAO object for table data access.
func NewConfigClusterDao(handlers ...gdb.ModelHandler) *ConfigClusterDao {
	return &ConfigClusterDao{
		group:    "default",
		table:    "config_cluster",
		columns:  configClusterColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *ConfigClusterDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *ConfigClusterDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *ConfigClusterDao) Columns() ConfigClusterColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *ConfigClusterDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *ConfigClusterDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *ConfigClusterDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
