// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// SysAttachmentUsage is the golang structure of table sys_attachment_usage for DAO operations like Where/Data.
type SysAttachmentUsage struct {
	g.Meta          `orm:"table:sys_attachment_usage, do:true"`
	TenantId        any         //
	StorageConfigId any         // 存储配置 ID（sys_attachment.storage_config_id，0 表示旧数据没有记录配置）；弱关系，配置删除后用量照样保留，按配置统计时显示为未知配置
	FileCount       any         // 附件行数，含回收站里的（还占着存储）
	LiveCount       any         // 未删除的附件数（deleted_at 为空，含系统生成的导出文件）
	TotalSize       any         // 附件大小合计（字节），含回收站里的，与存储配额一致
	CreatedAt       *gtime.Time //
	UpdatedAt       *gtime.Time //
}
