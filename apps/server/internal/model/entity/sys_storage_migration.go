// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"
)

// SysStorageMigration is the golang structure for table sys_storage_migration.
type SysStorageMigration struct {
	Id                  int64       `json:"id"                   orm:"id"                   description:""`
	SourceConfigId      int64       `json:"source_config_id"     orm:"source_config_id"     description:""`
	TargetConfigId      int64       `json:"target_config_id"     orm:"target_config_id"     description:""`
	Status              string      `json:"status"               orm:"status"               description:"running 进行中；done 已处理完全部文件；stopped 管理员停止或目标存储不可用而停止，last_error 说明原因"`
	TotalCount          int         `json:"total_count"          orm:"total_count"          description:""`
	MigratedCount       int         `json:"migrated_count"       orm:"migrated_count"       description:""`
	FailedCount         int         `json:"failed_count"         orm:"failed_count"         description:""`
	CursorTenantId      string      `json:"cursor_tenant_id"     orm:"cursor_tenant_id"     description:"按租户编号顺序处理，记录正在处理的租户"`
	CursorAttachmentId  int64       `json:"cursor_attachment_id" orm:"cursor_attachment_id" description:"当前租户已处理到的附件编号，失败的文件跳过并计入 failed_count"`
	LastError           string      `json:"last_error"           orm:"last_error"           description:""`
	TextParams          *gjson.Json `json:"text_params"          orm:"text_params"          description:"last_error 的参数：失败原因存翻译编码，读出时按查看人的语言渲染"`
	ConsecutiveFailures int         `json:"consecutive_failures" orm:"consecutive_failures" description:"连续写入目标存储失败的次数；成功一次清零，达到上限后停止迁移"`
	CreatedBy           int64       `json:"created_by"           orm:"created_by"           description:""`
	CreatedAt           *gtime.Time `json:"created_at"           orm:"created_at"           description:""`
	UpdatedAt           *gtime.Time `json:"updated_at"           orm:"updated_at"           description:""`
	FinishedAt          *gtime.Time `json:"finished_at"          orm:"finished_at"          description:""`
}
