// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantBackupRecord is the golang structure for table tenant_backup_record.
type TenantBackupRecord struct {
	Id        string      `json:"id"         orm:"id"         description:""`
	TenantId  string      `json:"tenant_id"  orm:"tenant_id"  description:""`
	Type      string      `json:"type"       orm:"type"       description:""`
	Status    string      `json:"status"     orm:"status"     description:"状态: queued/running/success/failed/restored"`
	Path      string      `json:"path"       orm:"path"       description:""`
	Size      int64       `json:"size"       orm:"size"       description:""`
	Error     string      `json:"error"      orm:"error"      description:""`
	Remark    string      `json:"remark"     orm:"remark"     description:""`
	CreatedBy int64       `json:"created_by" orm:"created_by" description:""`
	UpdatedBy int64       `json:"updated_by" orm:"updated_by" description:""`
	CreatedAt *gtime.Time `json:"created_at" orm:"created_at" description:""`
	UpdatedAt *gtime.Time `json:"updated_at" orm:"updated_at" description:""`
	Driver    string      `json:"driver"     orm:"driver"     description:"备份文件存储驱动: local/s3/minio/oss"`
	ObjectKey string      `json:"object_key" orm:"object_key" description:"对象存储 Key，本地存储时为本地路径"`
	Url       string      `json:"url"        orm:"url"        description:"对象存储公开访问地址，可为空"`
}
