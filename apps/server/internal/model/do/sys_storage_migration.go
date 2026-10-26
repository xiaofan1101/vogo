// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// SysStorageMigration is the golang structure of table sys_storage_migration for DAO operations like Where/Data.
type SysStorageMigration struct {
	g.Meta             `orm:"table:sys_storage_migration, do:true"`
	Id                 any         //
	SourceConfigId     any         //
	TargetConfigId     any         //
	Status             any         //
	TotalCount         any         //
	MigratedCount      any         //
	FailedCount        any         //
	CursorTenantId     any         // 按租户编号顺序处理，记录正在处理的租户
	CursorAttachmentId any         // 当前租户已处理到的附件编号，失败的文件跳过并计入 failed_count
	LastError          any         //
	CreatedBy          any         //
	CreatedAt          *gtime.Time //
	UpdatedAt          *gtime.Time //
	FinishedAt         *gtime.Time //
}
