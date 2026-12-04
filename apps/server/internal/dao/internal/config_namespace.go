// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// ConfigNamespaceDao is the data access object for the table config_namespace.
type ConfigNamespaceDao struct {
	table    string                 // table is the underlying table name of the DAO.
	group    string                 // group is the database configuration group name of the current DAO.
	columns  ConfigNamespaceColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler     // handlers for customized model modification.
}

// ConfigNamespaceColumns defines and stores column names for the table config_namespace.
type ConfigNamespaceColumns struct {
	Id                   string //
	TenantId             string //
	AppId                string //
	ClusterId            string //
	Name                 string //
	Format               string //
	IsPublic             string // 是否允许同租户其他应用关联
	CurrentReleaseId     string //
	CurrentGrayReleaseId string //
	DraftVersion         string //
	NotificationId       string // 发布通知 ID：发布、回滚、审批通过、停止灰度时换新值，长轮询客户端看到变化就重新拉取配置；0 表示还没有发布
	Status               string //
	Remark               string //
	CreatedBy            string //
	UpdatedBy            string //
	DeletedBy            string //
	CreatedAt            string //
	UpdatedAt            string //
	DeletedAt            string //
}

// configNamespaceColumns holds the columns for the table config_namespace.
var configNamespaceColumns = ConfigNamespaceColumns{
	Id:                   "id",
	TenantId:             "tenant_id",
	AppId:                "app_id",
	ClusterId:            "cluster_id",
	Name:                 "name",
	Format:               "format",
	IsPublic:             "is_public",
	CurrentReleaseId:     "current_release_id",
	CurrentGrayReleaseId: "current_gray_release_id",
	DraftVersion:         "draft_version",
	NotificationId:       "notification_id",
	Status:               "status",
	Remark:               "remark",
	CreatedBy:            "created_by",
	UpdatedBy:            "updated_by",
	DeletedBy:            "deleted_by",
	CreatedAt:            "created_at",
	UpdatedAt:            "updated_at",
	DeletedAt:            "deleted_at",
}

// NewConfigNamespaceDao creates and returns a new DAO object for table data access.
func NewConfigNamespaceDao(handlers ...gdb.ModelHandler) *ConfigNamespaceDao {
	return &ConfigNamespaceDao{
		group:    "default",
		table:    "config_namespace",
		columns:  configNamespaceColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *ConfigNamespaceDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *ConfigNamespaceDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *ConfigNamespaceDao) Columns() ConfigNamespaceColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *ConfigNamespaceDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *ConfigNamespaceDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *ConfigNamespaceDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
