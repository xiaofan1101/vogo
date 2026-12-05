// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// SysStorageMigration is the golang structure of table sys_storage_migration for DAO operations like Where/Data.
type SysStorageMigration struct {
	g.Meta              `orm:"table:sys_storage_migration, do:true"`
	Id                  any         //
	SourceConfigId      any         //
	TargetConfigId      any         //
	Status              any         // running 进行中；done 已处理完全部文件；stopped 管理员停止或目标存储不可用而停止，last_error 说明原因
	TotalCount          any         //
	MigratedCount       any         //
	FailedCount         any         //
	CursorTenantId      any         // 按租户编号顺序处理，记录正在处理的租户
	CursorAttachmentId  any         // 当前租户已处理到的附件编号，失败的文件跳过并计入 failed_count
	LastError           any         //
	TextParams          *gjson.Json // last_error 的参数：失败原因存翻译编码，读出时按查看人的语言渲染
	ConsecutiveFailures any         // 连续写入目标存储失败的次数；成功一次清零，达到上限后停止迁移
	CreatedBy           any         //
	CreatedAt           *gtime.Time //
	UpdatedAt           *gtime.Time //
	FinishedAt          *gtime.Time //
}
