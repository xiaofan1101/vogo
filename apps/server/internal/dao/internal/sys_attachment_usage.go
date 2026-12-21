// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// SysAttachmentUsageDao is the data access object for the table sys_attachment_usage.
type SysAttachmentUsageDao struct {
	table    string                    // table is the underlying table name of the DAO.
	group    string                    // group is the database configuration group name of the current DAO.
	columns  SysAttachmentUsageColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler        // handlers for customized model modification.
}

// SysAttachmentUsageColumns defines and stores column names for the table sys_attachment_usage.
type SysAttachmentUsageColumns struct {
	TenantId        string //
	StorageConfigId string // 存储配置 ID（sys_attachment.storage_config_id，0 表示旧数据没有记录配置）；弱关系，配置删除后用量照样保留，按配置统计时显示为未知配置
	FileCount       string // 附件行数，含回收站里的（还占着存储）
	LiveCount       string // 未删除的附件数（deleted_at 为空，含系统生成的导出文件）
	TotalSize       string // 附件大小合计（字节），含回收站里的，与存储配额一致
	CreatedAt       string //
	UpdatedAt       string //
}

// sysAttachmentUsageColumns holds the columns for the table sys_attachment_usage.
var sysAttachmentUsageColumns = SysAttachmentUsageColumns{
	TenantId:        "tenant_id",
	StorageConfigId: "storage_config_id",
	FileCount:       "file_count",
	LiveCount:       "live_count",
	TotalSize:       "total_size",
	CreatedAt:       "created_at",
	UpdatedAt:       "updated_at",
}

// NewSysAttachmentUsageDao creates and returns a new DAO object for table data access.
func NewSysAttachmentUsageDao(handlers ...gdb.ModelHandler) *SysAttachmentUsageDao {
	return &SysAttachmentUsageDao{
		group:    "default",
		table:    "sys_attachment_usage",
		columns:  sysAttachmentUsageColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *SysAttachmentUsageDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *SysAttachmentUsageDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *SysAttachmentUsageDao) Columns() SysAttachmentUsageColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *SysAttachmentUsageDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *SysAttachmentUsageDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *SysAttachmentUsageDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
