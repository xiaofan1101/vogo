// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// SysAttachmentChunkPartDao is the data access object for the table sys_attachment_chunk_part.
type SysAttachmentChunkPartDao struct {
	table    string                        // table is the underlying table name of the DAO.
	group    string                        // group is the database configuration group name of the current DAO.
	columns  SysAttachmentChunkPartColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler            // handlers for customized model modification.
}

// SysAttachmentChunkPartColumns defines and stores column names for the table sys_attachment_chunk_part.
type SysAttachmentChunkPartColumns struct {
	Id         string //
	TenantId   string //
	UploadId   string // 所属续传记录 sys_attachment_chunk_upload.id（强关系）
	ChunkIndex string // 分片序号，从 0 开始；对象存储的分片编号为序号加 1
	Size       string //
	Etag       string // 对象存储返回的分片 ETag，合并时按序提交；本地存储为空
	CreatedAt  string //
	UpdatedAt  string //
}

// sysAttachmentChunkPartColumns holds the columns for the table sys_attachment_chunk_part.
var sysAttachmentChunkPartColumns = SysAttachmentChunkPartColumns{
	Id:         "id",
	TenantId:   "tenant_id",
	UploadId:   "upload_id",
	ChunkIndex: "chunk_index",
	Size:       "size",
	Etag:       "etag",
	CreatedAt:  "created_at",
	UpdatedAt:  "updated_at",
}

// NewSysAttachmentChunkPartDao creates and returns a new DAO object for table data access.
func NewSysAttachmentChunkPartDao(handlers ...gdb.ModelHandler) *SysAttachmentChunkPartDao {
	return &SysAttachmentChunkPartDao{
		group:    "default",
		table:    "sys_attachment_chunk_part",
		columns:  sysAttachmentChunkPartColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *SysAttachmentChunkPartDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *SysAttachmentChunkPartDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *SysAttachmentChunkPartDao) Columns() SysAttachmentChunkPartColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *SysAttachmentChunkPartDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *SysAttachmentChunkPartDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *SysAttachmentChunkPartDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
