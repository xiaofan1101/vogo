// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// SysExportTask is the golang structure of table sys_export_task for DAO operations like Where/Data.
type SysExportTask struct {
	g.Meta       `orm:"table:sys_export_task, do:true"`
	Id           any         //
	TenantId     any         //
	ExportType   any         //
	Query        *gjson.Json //
	Status       any         //
	Progress     any         //
	RowCount     any         //
	FileName     any         //
	AttachmentId any         //
	Error        any         //
	TextParams   *gjson.Json // error 的参数：失败原因存翻译编码，读出时按查看人的语言渲染
	ExpiresAt    *gtime.Time //
	StartedAt    *gtime.Time //
	FinishedAt   *gtime.Time //
	QueuedAt     *gtime.Time // 开始排队的时间；人工重试时更新，用于计算积压时长
	CreatedBy    any         //
	UpdatedBy    any         //
	DeletedBy    any         //
	CreatedAt    *gtime.Time //
	UpdatedAt    *gtime.Time //
	DeletedAt    *gtime.Time //
}
