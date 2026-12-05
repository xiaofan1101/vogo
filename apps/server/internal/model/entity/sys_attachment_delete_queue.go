// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/encoding/gjson"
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
	TextParams     *gjson.Json `json:"text_params"     orm:"text_params"     description:"error 的参数：失败原因存翻译编码，读出时按查看人的语言渲染"`
	RetryCount     int         `json:"retry_count"     orm:"retry_count"     description:""`
	CreatedAt      *gtime.Time `json:"created_at"      orm:"created_at"      description:""`
	QueuedAt       *gtime.Time `json:"queued_at"       orm:"queued_at"       description:"开始等待处理的时间；人工重试或重新申请清理时更新，用于计算积压时长"`
	ProcessedAt    *gtime.Time `json:"processed_at"    orm:"processed_at"    description:""`
	PurgeRequested bool        `json:"purge_requested" orm:"purge_requested" description:"已请求永久删除；对象清理成功后才移除元数据，与恢复互斥"`
}
