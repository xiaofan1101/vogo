// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// SysStorageConfigDao is the data access object for the table sys_storage_config.
type SysStorageConfigDao struct {
	table    string                  // table is the underlying table name of the DAO.
	group    string                  // group is the database configuration group name of the current DAO.
	columns  SysStorageConfigColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler      // handlers for customized model modification.
}

// SysStorageConfigColumns defines and stores column names for the table sys_storage_config.
type SysStorageConfigColumns struct {
	Id            string //
	Name          string //
	Driver        string // local 本地目录；s3、minio、cos（腾讯云 COS）、us3（UCloud US3）走 S3 协议，oss（阿里云 OSS）走 OSS 协议
	LocalPath     string //
	Endpoint      string //
	Bucket        string //
	Region        string //
	PublicBaseUrl string //
	AccessKey     string // AccessKey ID；S3 / MinIO 为空时使用环境变量或云上角色凭据，OSS、COS、US3 必填
	SecretCipher  string // 加密后的 SecretKey，接口不回传
	IsDefault     string //
	Status        string //
	InUse         string // 已有附件使用该配置，之后只能停用
	Remark        string //
	CreatedBy     string //
	UpdatedBy     string //
	CreatedAt     string //
	UpdatedAt     string //
}

// sysStorageConfigColumns holds the columns for the table sys_storage_config.
var sysStorageConfigColumns = SysStorageConfigColumns{
	Id:            "id",
	Name:          "name",
	Driver:        "driver",
	LocalPath:     "local_path",
	Endpoint:      "endpoint",
	Bucket:        "bucket",
	Region:        "region",
	PublicBaseUrl: "public_base_url",
	AccessKey:     "access_key",
	SecretCipher:  "secret_cipher",
	IsDefault:     "is_default",
	Status:        "status",
	InUse:         "in_use",
	Remark:        "remark",
	CreatedBy:     "created_by",
	UpdatedBy:     "updated_by",
	CreatedAt:     "created_at",
	UpdatedAt:     "updated_at",
}

// NewSysStorageConfigDao creates and returns a new DAO object for table data access.
func NewSysStorageConfigDao(handlers ...gdb.ModelHandler) *SysStorageConfigDao {
	return &SysStorageConfigDao{
		group:    "default",
		table:    "sys_storage_config",
		columns:  sysStorageConfigColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *SysStorageConfigDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *SysStorageConfigDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *SysStorageConfigDao) Columns() SysStorageConfigColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *SysStorageConfigDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *SysStorageConfigDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *SysStorageConfigDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
