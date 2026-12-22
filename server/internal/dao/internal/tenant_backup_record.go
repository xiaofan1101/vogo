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
	Id              string //
	TenantId        string //
	Type            string // 类型: manual 平台人工备份/archive 删除前归档/data_export 租户自助数据导出
	Status          string // 状态: queued/running/success/failed/expired（expired 仅数据导出，文件已按保留期清理）
	Path            string //
	Size            string //
	Error           string //
	Remark          string //
	Language        string // 发起数据导出的人的界面语言（zh-CN、en-US、zh-TW 等，见 i18n.Languages），导出包里的说明文件按这个语言生成；备份和归档用默认语言
	CreatedBy       string //
	UpdatedBy       string //
	CreatedAt       string //
	UpdatedAt       string //
	Driver          string // 备份文件存储驱动: local/s3/minio/oss/cos/us3，非 local 时与 storage_config_id 对应的存储配置一致
	ObjectKey       string // 对象存储 Key，本地存储时为本地路径
	Attempts        string // 已领取执行次数，恢复重试也计入
	LeaseToken      string // 当前执行租约标识，防止过期执行者覆盖结果
	LeaseUntil      string // 当前执行租约到期时间
	NextAttemptAt   string // 下一次可领取时间
	StartedAt       string // 最近一次执行开始时间
	FinishedAt      string // 最终完成时间
	ExpiresAt       string // 数据导出文件和下载资格的到期时间；仅 data_export 有值
	Progress        string // 人工备份、删除前归档的断点：做完的表和进行中的表写到哪一批（主键、行数、压缩片段的长度和校验状态），中断后接着做
	StorageConfigId string // 文件同步到的平台存储配置（sys_storage_config.id）；NULL 表示只存本地备份目录。创建时按系统配置的备份存放位置记下，之后的上传、下载和清理都用这一套
}

// tenantBackupRecordColumns holds the columns for the table tenant_backup_record.
var tenantBackupRecordColumns = TenantBackupRecordColumns{
	Id:              "id",
	TenantId:        "tenant_id",
	Type:            "type",
	Status:          "status",
	Path:            "path",
	Size:            "size",
	Error:           "error",
	Remark:          "remark",
	Language:        "language",
	CreatedBy:       "created_by",
	UpdatedBy:       "updated_by",
	CreatedAt:       "created_at",
	UpdatedAt:       "updated_at",
	Driver:          "driver",
	ObjectKey:       "object_key",
	Attempts:        "attempts",
	LeaseToken:      "lease_token",
	LeaseUntil:      "lease_until",
	NextAttemptAt:   "next_attempt_at",
	StartedAt:       "started_at",
	FinishedAt:      "finished_at",
	ExpiresAt:       "expires_at",
	Progress:        "progress",
	StorageConfigId: "storage_config_id",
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
