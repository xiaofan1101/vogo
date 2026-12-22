// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// SysAttachmentUsage is the golang structure for table sys_attachment_usage.
type SysAttachmentUsage struct {
	TenantId        string      `json:"tenant_id"         orm:"tenant_id"         description:""`
	StorageConfigId int64       `json:"storage_config_id" orm:"storage_config_id" description:"存储配置 ID（sys_attachment.storage_config_id，0 表示旧数据没有记录配置）；弱关系，配置删除后用量照样保留，按配置统计时显示为未知配置"`
	FileCount       int64       `json:"file_count"        orm:"file_count"        description:"附件行数，含回收站里的（还占着存储）"`
	LiveCount       int64       `json:"live_count"        orm:"live_count"        description:"未删除的附件数（deleted_at 为空，含系统生成的导出文件）"`
	TotalSize       int64       `json:"total_size"        orm:"total_size"        description:"附件大小合计（字节），含回收站里的，与存储配额一致"`
	CreatedAt       *gtime.Time `json:"created_at"        orm:"created_at"        description:""`
	UpdatedAt       *gtime.Time `json:"updated_at"        orm:"updated_at"        description:""`
}
