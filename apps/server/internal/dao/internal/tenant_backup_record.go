// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// TenantBackupRecordDao is the data access object for the table tenant_backup_record.
type TenantBackupRecordDao struct {
	table    string                    // table is the underlying table name of the DAO.
	group    string                    // group is the database configuration group name of the current DAO.
	columns  TenantBackupRecordColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler        // handlers for customized model modification.
}

// TenantBackupRecordColumns defines and stores column names for the table tenant_backup_record.
type TenantBackupRecordColumns struct {
	Id            string //
	TenantId      string //
	Type          string //
	Status        string // 状态: queued/running/success/failed
	Path          string //
	Size          string //
	Error         string //
	Remark        string //
	CreatedBy     string //
	UpdatedBy     string //
	CreatedAt     string //
	UpdatedAt     string //
	Driver        string // 备份文件存储驱动: local/s3/minio/oss
	ObjectKey     string // 对象存储 Key，本地存储时为本地路径
	Url           string // 对象存储公开访问地址，可为空
	Attempts      string // 已领取执行次数，恢复重试也计入
	LeaseToken    string // 当前执行租约标识，防止过期执行者覆盖结果
	LeaseUntil    string // 当前执行租约到期时间
	NextAttemptAt string // 下一次可领取时间
	StartedAt     string // 最近一次执行开始时间
	FinishedAt    string // 最终完成时间
}

// tenantBackupRecordColumns holds the columns for the table tenant_backup_record.
var tenantBackupRecordColumns = TenantBackupRecordColumns{
	Id:            "id",
	TenantId:      "tenant_id",
	Type:          "type",
	Status:        "status",
	Path:          "path",
	Size:          "size",
	Error:         "error",
	Remark:        "remark",
	CreatedBy:     "created_by",
	UpdatedBy:     "updated_by",
	CreatedAt:     "created_at",
	UpdatedAt:     "updated_at",
	Driver:        "driver",
	ObjectKey:     "object_key",
	Url:           "url",
	Attempts:      "attempts",
	LeaseToken:    "lease_token",
	LeaseUntil:    "lease_until",
	NextAttemptAt: "next_attempt_at",
	StartedAt:     "started_at",
	FinishedAt:    "finished_at",
}

// NewTenantBackupRecordDao creates and returns a new DAO object for table data access.
func NewTenantBackupRecordDao(handlers ...gdb.ModelHandler) *TenantBackupRecordDao {
	return &TenantBackupRecordDao{
		group:    "default",
		table:    "tenant_backup_record",
		columns:  tenantBackupRecordColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *TenantBackupRecordDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *TenantBackupRecordDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *TenantBackupRecordDao) Columns() TenantBackupRecordColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *TenantBackupRecordDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *TenantBackupRecordDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *TenantBackupRecordDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
