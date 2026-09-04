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
	Error        any         //
	ExpiresAt    *gtime.Time //
	StartedAt    *gtime.Time //
	FinishedAt   *gtime.Time //
	CreatedBy    any         //
	UpdatedBy    any         //
	DeletedBy    any         //
	CreatedAt    *gtime.Time //
	UpdatedAt    *gtime.Time //
	DeletedAt    *gtime.Time //
	AttachmentId any         //
}
