// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"
)

// SysExportTask is the golang structure for table sys_export_task.
type SysExportTask struct {
	Id           int64       `json:"id"            orm:"id"            description:""`
	TenantId     string      `json:"tenant_id"     orm:"tenant_id"     description:""`
	ExportType   string      `json:"export_type"   orm:"export_type"   description:""`
	Query        *gjson.Json `json:"query"         orm:"query"         description:""`
	Status       string      `json:"status"        orm:"status"        description:""`
	Progress     int         `json:"progress"      orm:"progress"      description:""`
	RowCount     int         `json:"row_count"     orm:"row_count"     description:""`
	FileName     string      `json:"file_name"     orm:"file_name"     description:""`
	AttachmentId int64       `json:"attachment_id" orm:"attachment_id" description:""`
	Error        string      `json:"error"         orm:"error"         description:""`
	TextParams   *gjson.Json `json:"text_params"   orm:"text_params"   description:"error 的参数：失败原因存翻译编码，读出时按查看人的语言渲染"`
	ExpiresAt    *gtime.Time `json:"expires_at"    orm:"expires_at"    description:""`
	StartedAt    *gtime.Time `json:"started_at"    orm:"started_at"    description:""`
	FinishedAt   *gtime.Time `json:"finished_at"   orm:"finished_at"   description:""`
	QueuedAt     *gtime.Time `json:"queued_at"     orm:"queued_at"     description:"开始排队的时间；人工重试时更新，用于计算积压时长"`
	CreatedBy    int64       `json:"created_by"    orm:"created_by"    description:""`
	UpdatedBy    int64       `json:"updated_by"    orm:"updated_by"    description:""`
	DeletedBy    int64       `json:"deleted_by"    orm:"deleted_by"    description:""`
	CreatedAt    *gtime.Time `json:"created_at"    orm:"created_at"    description:""`
	UpdatedAt    *gtime.Time `json:"updated_at"    orm:"updated_at"    description:""`
	DeletedAt    *gtime.Time `json:"deleted_at"    orm:"deleted_at"    description:""`
}
