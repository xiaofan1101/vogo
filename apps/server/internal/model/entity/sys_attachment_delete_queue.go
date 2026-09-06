// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// SysAttachmentDeleteQueue is the golang structure for table sys_attachment_delete_queue.
type SysAttachmentDeleteQueue struct {
	Id             int64       `json:"id"              orm:"id"              description:""`
	TenantId       string      `json:"tenant_id"       orm:"tenant_id"       description:""`
	AttachmentId   int64       `json:"attachment_id"   orm:"attachment_id"   description:""`
	Driver         string      `json:"driver"          orm:"driver"          description:""`
	Path           string      `json:"path"            orm:"path"            description:""`
	Url            string      `json:"url"             orm:"url"             description:""`
	Status         string      `json:"status"          orm:"status"          description:""`
	Error          string      `json:"error"           orm:"error"           description:""`
	RetryCount     int         `json:"retry_count"     orm:"retry_count"     description:""`
	CreatedAt      *gtime.Time `json:"created_at"      orm:"created_at"      description:""`
	ProcessedAt    *gtime.Time `json:"processed_at"    orm:"processed_at"    description:""`
	PurgeRequested bool        `json:"purge_requested" orm:"purge_requested" description:"已请求永久删除；对象清理成功后才移除元数据，与恢复互斥"`
}
