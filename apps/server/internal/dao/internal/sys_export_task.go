// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// SysExportTaskDao is the data access object for the table sys_export_task.
type SysExportTaskDao struct {
	table    string               // table is the underlying table name of the DAO.
	group    string               // group is the database configuration group name of the current DAO.
	columns  SysExportTaskColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler   // handlers for customized model modification.
}

// SysExportTaskColumns defines and stores column names for the table sys_export_task.
type SysExportTaskColumns struct {
	Id           string //
	TenantId     string //
	ExportType   string //
	Query        string //
	Status       string //
	Progress     string //
	RowCount     string //
	FileName     string //
	AttachmentId string //
	Error        string //
	TextParams   string // error 的参数：失败原因存翻译编码，读出时按查看人的语言渲染
	ExpiresAt    string //
	StartedAt    string //
	FinishedAt   string //
	QueuedAt     string // 开始排队的时间；人工重试时更新，用于计算积压时长
	CreatedBy    string //
	UpdatedBy    string //
	DeletedBy    string //
	CreatedAt    string //
	UpdatedAt    string //
	DeletedAt    string //
}

// sysExportTaskColumns holds the columns for the table sys_export_task.
var sysExportTaskColumns = SysExportTaskColumns{
	Id:           "id",
	TenantId:     "tenant_id",
	ExportType:   "export_type",
	Query:        "query",
	Status:       "status",
	Progress:     "progress",
	RowCount:     "row_count",
	FileName:     "file_name",
	AttachmentId: "attachment_id",
	Error:        "error",
	TextParams:   "text_params",
	ExpiresAt:    "expires_at",
	StartedAt:    "started_at",
	FinishedAt:   "finished_at",
	QueuedAt:     "queued_at",
	CreatedBy:    "created_by",
	UpdatedBy:    "updated_by",
	DeletedBy:    "deleted_by",
	CreatedAt:    "created_at",
	UpdatedAt:    "updated_at",
	DeletedAt:    "deleted_at",
}

// NewSysExportTaskDao creates and returns a new DAO object for table data access.
func NewSysExportTaskDao(handlers ...gdb.ModelHandler) *SysExportTaskDao {
	return &SysExportTaskDao{
		group:    "default",
		table:    "sys_export_task",
		columns:  sysExportTaskColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *SysExportTaskDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *SysExportTaskDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *SysExportTaskDao) Columns() SysExportTaskColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *SysExportTaskDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *SysExportTaskDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *SysExportTaskDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
