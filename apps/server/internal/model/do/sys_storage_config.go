// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// SysStorageConfig is the golang structure of table sys_storage_config for DAO operations like Where/Data.
type SysStorageConfig struct {
	g.Meta        `orm:"table:sys_storage_config, do:true"`
	Id            any         //
	Name          any         //
	Driver        any         // local 本地目录；s3、minio、cos（腾讯云 COS）、us3（UCloud US3）走 S3 协议，oss（阿里云 OSS）走 OSS 协议
	LocalPath     any         //
	Endpoint      any         //
	Bucket        any         //
	Region        any         //
	PublicBaseUrl any         //
	AccessKey     any         // AccessKey ID；S3 / MinIO 为空时使用环境变量或云上角色凭据，OSS、COS、US3 必填
	SecretCipher  any         // 加密后的 SecretKey，接口不回传
	IsDefault     any         //
	Status        any         //
	InUse         any         // 已有附件使用该配置，之后只能停用
	Remark        any         //
	CreatedBy     any         //
	UpdatedBy     any         //
	CreatedAt     *gtime.Time //
	UpdatedAt     *gtime.Time //
}
