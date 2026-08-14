// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// ConfigReleaseDao is the data access object for the table config_release.
type ConfigReleaseDao struct {
	table    string               // table is the underlying table name of the DAO.
	group    string               // group is the database configuration group name of the current DAO.
	columns  ConfigReleaseColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler   // handlers for customized model modification.
}

// ConfigReleaseColumns defines and stores column names for the table config_release.
type ConfigReleaseColumns struct {
	Id                 string //
	TenantId           string //
	NamespaceId        string //
	ReleaseKey         string //
	Version            string //
	SourceDraftVersion string // 创建发布时的草稿版本，用于避免回滚覆盖后续编辑
	Title              string //
	Comment            string //
	ReleaseType        string // 发布类型: normal/gray/rollback
	Snapshot           string //
	Checksum           string //
	GrayRule           string //
	Status             string // 状态: pending/published/rejected/stopped
	BaseReleaseId      string //
	RequestedBy        string //
	ReviewedBy         string //
	ReviewComment      string //
	RequestedAt        string //
	ReviewedAt         string //
	PublishedAt        string //
	CreatedAt          string //
	UpdatedAt          string //
}

// configReleaseColumns holds the columns for the table config_release.
var configReleaseColumns = ConfigReleaseColumns{
	Id:                 "id",
	TenantId:           "tenant_id",
	NamespaceId:        "namespace_id",
	ReleaseKey:         "release_key",
	Version:            "version",
	SourceDraftVersion: "source_draft_version",
	Title:              "title",
	Comment:            "comment",
	ReleaseType:        "release_type",
	Snapshot:           "snapshot",
	Checksum:           "checksum",
	GrayRule:           "gray_rule",
	Status:             "status",
	BaseReleaseId:      "base_release_id",
	RequestedBy:        "requested_by",
	ReviewedBy:         "reviewed_by",
	ReviewComment:      "review_comment",
	RequestedAt:        "requested_at",
	ReviewedAt:         "reviewed_at",
	PublishedAt:        "published_at",
	CreatedAt:          "created_at",
	UpdatedAt:          "updated_at",
}

// NewConfigReleaseDao creates and returns a new DAO object for table data access.
func NewConfigReleaseDao(handlers ...gdb.ModelHandler) *ConfigReleaseDao {
	return &ConfigReleaseDao{
		group:    "default",
		table:    "config_release",
		columns:  configReleaseColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *ConfigReleaseDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *ConfigReleaseDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *ConfigReleaseDao) Columns() ConfigReleaseColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *ConfigReleaseDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *ConfigReleaseDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *ConfigReleaseDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
