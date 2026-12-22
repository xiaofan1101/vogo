// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// SysAttachmentDeleteQueueDao is the data access object for the table sys_attachment_delete_queue.
type SysAttachmentDeleteQueueDao struct {
	table    string                          // table is the underlying table name of the DAO.
	group    string                          // group is the database configuration group name of the current DAO.
	columns  SysAttachmentDeleteQueueColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler              // handlers for customized model modification.
}

// SysAttachmentDeleteQueueColumns defines and stores column names for the table sys_attachment_delete_queue.
type SysAttachmentDeleteQueueColumns struct {
	Id             string //
	TenantId       string //
	AttachmentId   string //
	Driver         string //
	Path           string //
	Url            string //
	Status         string //
	Error          string //
	TextParams     string // error 的参数：失败原因存翻译编码，读出时按查看人的语言渲染
	RetryCount     string //
	CreatedAt      string //
	QueuedAt       string // 开始等待处理的时间；人工重试或重新申请清理时更新，用于计算积压时长
	ProcessedAt    string //
	PurgeRequested string // 已请求永久删除；对象清理成功后才移除元数据，与恢复互斥
}

// sysAttachmentDeleteQueueColumns holds the columns for the table sys_attachment_delete_queue.
var sysAttachmentDeleteQueueColumns = SysAttachmentDeleteQueueColumns{
	Id:             "id",
	TenantId:       "tenant_id",
	AttachmentId:   "attachment_id",
	Driver:         "driver",
	Path:           "path",
	Url:            "url",
	Status:         "status",
	Error:          "error",
	TextParams:     "text_params",
	RetryCount:     "retry_count",
	CreatedAt:      "created_at",
	QueuedAt:       "queued_at",
	ProcessedAt:    "processed_at",
	PurgeRequested: "purge_requested",
}

// NewSysAttachmentDeleteQueueDao creates and returns a new DAO object for table data access.
func NewSysAttachmentDeleteQueueDao(handlers ...gdb.ModelHandler) *SysAttachmentDeleteQueueDao {
	return &SysAttachmentDeleteQueueDao{
		group:    "default",
		table:    "sys_attachment_delete_queue",
		columns:  sysAttachmentDeleteQueueColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *SysAttachmentDeleteQueueDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *SysAttachmentDeleteQueueDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *SysAttachmentDeleteQueueDao) Columns() SysAttachmentDeleteQueueColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *SysAttachmentDeleteQueueDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *SysAttachmentDeleteQueueDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *SysAttachmentDeleteQueueDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
