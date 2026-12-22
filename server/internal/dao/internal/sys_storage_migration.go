// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// SysStorageMigrationDao is the data access object for the table sys_storage_migration.
type SysStorageMigrationDao struct {
	table    string                     // table is the underlying table name of the DAO.
	group    string                     // group is the database configuration group name of the current DAO.
	columns  SysStorageMigrationColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler         // handlers for customized model modification.
}

// SysStorageMigrationColumns defines and stores column names for the table sys_storage_migration.
type SysStorageMigrationColumns struct {
	Id                  string //
	SourceConfigId      string //
	TargetConfigId      string //
	Status              string // running 进行中；done 已处理完全部文件；stopped 管理员停止或目标存储不可用而停止，last_error 说明原因
	TotalCount          string //
	MigratedCount       string //
	FailedCount         string //
	CursorTenantId      string // 按租户编号顺序处理，记录正在处理的租户
	CursorAttachmentId  string // 当前租户已处理到的附件编号，失败的文件跳过并计入 failed_count
	LastError           string //
	TextParams          string // last_error 的参数：失败原因存翻译编码，读出时按查看人的语言渲染
	ConsecutiveFailures string // 连续写入目标存储失败的次数；成功一次清零，达到上限后停止迁移
	CreatedBy           string //
	CreatedAt           string //
	UpdatedAt           string //
	FinishedAt          string //
}

// sysStorageMigrationColumns holds the columns for the table sys_storage_migration.
var sysStorageMigrationColumns = SysStorageMigrationColumns{
	Id:                  "id",
	SourceConfigId:      "source_config_id",
	TargetConfigId:      "target_config_id",
	Status:              "status",
	TotalCount:          "total_count",
	MigratedCount:       "migrated_count",
	FailedCount:         "failed_count",
	CursorTenantId:      "cursor_tenant_id",
	CursorAttachmentId:  "cursor_attachment_id",
	LastError:           "last_error",
	TextParams:          "text_params",
	ConsecutiveFailures: "consecutive_failures",
	CreatedBy:           "created_by",
	CreatedAt:           "created_at",
	UpdatedAt:           "updated_at",
	FinishedAt:          "finished_at",
}

// NewSysStorageMigrationDao creates and returns a new DAO object for table data access.
func NewSysStorageMigrationDao(handlers ...gdb.ModelHandler) *SysStorageMigrationDao {
	return &SysStorageMigrationDao{
		group:    "default",
		table:    "sys_storage_migration",
		columns:  sysStorageMigrationColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *SysStorageMigrationDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *SysStorageMigrationDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *SysStorageMigrationDao) Columns() SysStorageMigrationColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *SysStorageMigrationDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *SysStorageMigrationDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *SysStorageMigrationDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
