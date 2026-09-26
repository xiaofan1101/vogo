// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantBackupRecord is the golang structure for table tenant_backup_record.
type TenantBackupRecord struct {
	Id            string      `json:"id"              orm:"id"              description:""`
	TenantId      string      `json:"tenant_id"       orm:"tenant_id"       description:""`
	Type          string      `json:"type"            orm:"type"            description:""`
	Status        string      `json:"status"          orm:"status"          description:"状态: queued/running/success/failed"`
	Path          string      `json:"path"            orm:"path"            description:""`
	Size          int64       `json:"size"            orm:"size"            description:""`
	Error         string      `json:"error"           orm:"error"           description:""`
	Remark        string      `json:"remark"          orm:"remark"          description:""`
	CreatedBy     int64       `json:"created_by"      orm:"created_by"      description:""`
	UpdatedBy     int64       `json:"updated_by"      orm:"updated_by"      description:""`
	CreatedAt     *gtime.Time `json:"created_at"      orm:"created_at"      description:""`
	UpdatedAt     *gtime.Time `json:"updated_at"      orm:"updated_at"      description:""`
	Driver        string      `json:"driver"          orm:"driver"          description:"备份文件存储驱动: local/s3/minio/oss"`
	ObjectKey     string      `json:"object_key"      orm:"object_key"      description:"对象存储 Key，本地存储时为本地路径"`
	Url           string      `json:"url"             orm:"url"             description:"对象存储公开访问地址，可为空"`
	Attempts      int         `json:"attempts"        orm:"attempts"        description:"已领取执行次数，恢复重试也计入"`
	LeaseToken    string      `json:"lease_token"     orm:"lease_token"     description:"当前执行租约标识，防止过期执行者覆盖结果"`
	LeaseUntil    *gtime.Time `json:"lease_until"     orm:"lease_until"     description:"当前执行租约到期时间"`
	NextAttemptAt *gtime.Time `json:"next_attempt_at" orm:"next_attempt_at" description:"下一次可领取时间"`
	StartedAt     *gtime.Time `json:"started_at"      orm:"started_at"      description:"最近一次执行开始时间"`
	FinishedAt    *gtime.Time `json:"finished_at"     orm:"finished_at"     description:"最终完成时间"`
}
