// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// SysAttachmentDao is the data access object for the table sys_attachment.
type SysAttachmentDao struct {
	table    string               // table is the underlying table name of the DAO.
	group    string               // group is the database configuration group name of the current DAO.
	columns  SysAttachmentColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler   // handlers for customized model modification.
}

// SysAttachmentColumns defines and stores column names for the table sys_attachment.
type SysAttachmentColumns struct {
	Id              string //
	TenantId        string //
	Name            string //
	Url             string //
	Size            string //
	Ext             string //
	MimeType        string //
	Driver          string //
	StorageConfigId string // 上传时使用的平台存储配置 public.sys_storage_config.id
	Path            string //
	Status          string //
	CreatedBy       string //
	CreatedAt       string //
	UpdatedBy       string //
	DeletedBy       string //
	UpdatedAt       string //
	DeletedAt       string //
}

// sysAttachmentColumns holds the columns for the table sys_attachment.
var sysAttachmentColumns = SysAttachmentColumns{
	Id:              "id",
	TenantId:        "tenant_id",
	Name:            "name",
	Url:             "url",
	Size:            "size",
	Ext:             "ext",
	MimeType:        "mime_type",
	Driver:          "driver",
	StorageConfigId: "storage_config_id",
	Path:            "path",
	Status:          "status",
	CreatedBy:       "created_by",
	CreatedAt:       "created_at",
	UpdatedBy:       "updated_by",
	DeletedBy:       "deleted_by",
	UpdatedAt:       "updated_at",
	DeletedAt:       "deleted_at",
}

// NewSysAttachmentDao creates and returns a new DAO object for table data access.
func NewSysAttachmentDao(handlers ...gdb.ModelHandler) *SysAttachmentDao {
	return &SysAttachmentDao{
		group:    "default",
		table:    "sys_attachment",
		columns:  sysAttachmentColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *SysAttachmentDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *SysAttachmentDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *SysAttachmentDao) Columns() SysAttachmentColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *SysAttachmentDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *SysAttachmentDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *SysAttachmentDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
