// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// SysGalleryImageDao is the data access object for the table sys_gallery_image.
type SysGalleryImageDao struct {
	table    string                 // table is the underlying table name of the DAO.
	group    string                 // group is the database configuration group name of the current DAO.
	columns  SysGalleryImageColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler     // handlers for customized model modification.
}

// SysGalleryImageColumns defines and stores column names for the table sys_gallery_image.
type SysGalleryImageColumns struct {
	Id           string // 主键
	TenantId     string // 租户标识，default 为平台内置图片
	Name         string // 图片名称
	AttachmentId string // 同租户附件 ID
	Status       string // 状态：1 启用，2 停用
	Sort         string // 排序，越小越靠前
	CreatedBy    string // 创建人
	UpdatedBy    string // 最后操作人
	CreatedAt    string // 创建时间
	UpdatedAt    string // 更新时间
}

// sysGalleryImageColumns holds the columns for the table sys_gallery_image.
var sysGalleryImageColumns = SysGalleryImageColumns{
	Id:           "id",
	TenantId:     "tenant_id",
	Name:         "name",
	AttachmentId: "attachment_id",
	Status:       "status",
	Sort:         "sort",
	CreatedBy:    "created_by",
	UpdatedBy:    "updated_by",
	CreatedAt:    "created_at",
	UpdatedAt:    "updated_at",
}

// NewSysGalleryImageDao creates and returns a new DAO object for table data access.
func NewSysGalleryImageDao(handlers ...gdb.ModelHandler) *SysGalleryImageDao {
	return &SysGalleryImageDao{
		group:    "default",
		table:    "sys_gallery_image",
		columns:  sysGalleryImageColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *SysGalleryImageDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *SysGalleryImageDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *SysGalleryImageDao) Columns() SysGalleryImageColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *SysGalleryImageDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *SysGalleryImageDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *SysGalleryImageDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
