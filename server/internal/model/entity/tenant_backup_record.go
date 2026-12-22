// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantBackupRecord is the golang structure for table tenant_backup_record.
type TenantBackupRecord struct {
	Id              string      `json:"id"                orm:"id"                description:""`
	TenantId        string      `json:"tenant_id"         orm:"tenant_id"         description:""`
	Type            string      `json:"type"              orm:"type"              description:"类型: manual 平台人工备份/archive 删除前归档/data_export 租户自助数据导出"`
	Status          string      `json:"status"            orm:"status"            description:"状态: queued/running/success/failed/expired（expired 仅数据导出，文件已按保留期清理）"`
	Path            string      `json:"path"              orm:"path"              description:""`
	Size            int64       `json:"size"              orm:"size"              description:""`
	Error           string      `json:"error"             orm:"error"             description:""`
	Remark          string      `json:"remark"            orm:"remark"            description:""`
	Language        string      `json:"language"          orm:"language"          description:"发起数据导出的人的界面语言（zh-CN、en-US、zh-TW 等，见 i18n.Languages），导出包里的说明文件按这个语言生成；备份和归档用默认语言"`
	CreatedBy       int64       `json:"created_by"        orm:"created_by"        description:""`
	UpdatedBy       int64       `json:"updated_by"        orm:"updated_by"        description:""`
	CreatedAt       *gtime.Time `json:"created_at"        orm:"created_at"        description:""`
	UpdatedAt       *gtime.Time `json:"updated_at"        orm:"updated_at"        description:""`
	Driver          string      `json:"driver"            orm:"driver"            description:"备份文件存储驱动: local/s3/minio/oss/cos/us3，非 local 时与 storage_config_id 对应的存储配置一致"`
	ObjectKey       string      `json:"object_key"        orm:"object_key"        description:"对象存储 Key，本地存储时为本地路径"`
	Attempts        int         `json:"attempts"          orm:"attempts"          description:"已领取执行次数，恢复重试也计入"`
	LeaseToken      string      `json:"lease_token"       orm:"lease_token"       description:"当前执行租约标识，防止过期执行者覆盖结果"`
	LeaseUntil      *gtime.Time `json:"lease_until"       orm:"lease_until"       description:"当前执行租约到期时间"`
	NextAttemptAt   *gtime.Time `json:"next_attempt_at"   orm:"next_attempt_at"   description:"下一次可领取时间"`
	StartedAt       *gtime.Time `json:"started_at"        orm:"started_at"        description:"最近一次执行开始时间"`
	FinishedAt      *gtime.Time `json:"finished_at"       orm:"finished_at"       description:"最终完成时间"`
	ExpiresAt       *gtime.Time `json:"expires_at"        orm:"expires_at"        description:"数据导出文件和下载资格的到期时间；仅 data_export 有值"`
	Progress        *gjson.Json `json:"progress"          orm:"progress"          description:"人工备份、删除前归档的断点：做完的表和进行中的表写到哪一批（主键、行数、压缩片段的长度和校验状态），中断后接着做"`
	StorageConfigId int64       `json:"storage_config_id" orm:"storage_config_id" description:"文件同步到的平台存储配置（sys_storage_config.id）；NULL 表示只存本地备份目录。创建时按系统配置的备份存放位置记下，之后的上传、下载和清理都用这一套"`
}
