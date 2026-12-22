// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// SysStorageConfig is the golang structure for table sys_storage_config.
type SysStorageConfig struct {
	Id            int64       `json:"id"              orm:"id"              description:""`
	Name          string      `json:"name"            orm:"name"            description:""`
	Driver        string      `json:"driver"          orm:"driver"          description:"local 本地目录；s3、minio、cos（腾讯云 COS）、us3（UCloud US3）走 S3 协议，oss（阿里云 OSS）走 OSS 协议"`
	LocalPath     string      `json:"local_path"      orm:"local_path"      description:""`
	Endpoint      string      `json:"endpoint"        orm:"endpoint"        description:""`
	Bucket        string      `json:"bucket"          orm:"bucket"          description:""`
	Region        string      `json:"region"          orm:"region"          description:""`
	PublicBaseUrl string      `json:"public_base_url" orm:"public_base_url" description:""`
	AccessKey     string      `json:"access_key"      orm:"access_key"      description:"AccessKey ID；S3 / MinIO 为空时使用环境变量或云上角色凭据，OSS、COS、US3 必填"`
	SecretCipher  string      `json:"secret_cipher"   orm:"secret_cipher"   description:"加密后的 SecretKey，接口不回传"`
	IsDefault     bool        `json:"is_default"      orm:"is_default"      description:""`
	Status        int         `json:"status"          orm:"status"          description:""`
	InUse         bool        `json:"in_use"          orm:"in_use"          description:"已有附件使用该配置，之后只能停用"`
	Remark        string      `json:"remark"          orm:"remark"          description:""`
	CreatedBy     int64       `json:"created_by"      orm:"created_by"      description:""`
	UpdatedBy     int64       `json:"updated_by"      orm:"updated_by"      description:""`
	CreatedAt     *gtime.Time `json:"created_at"      orm:"created_at"      description:""`
	UpdatedAt     *gtime.Time `json:"updated_at"      orm:"updated_at"      description:""`
}
