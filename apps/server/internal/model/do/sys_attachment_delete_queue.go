// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// SysAttachmentDeleteQueue is the golang structure of table sys_attachment_delete_queue for DAO operations like Where/Data.
type SysAttachmentDeleteQueue struct {
	g.Meta         `orm:"table:sys_attachment_delete_queue, do:true"`
	Id             any         //
	TenantId       any         //
	AttachmentId   any         //
	Driver         any         //
	Path           any         //
	Url            any         //
	Status         any         //
	Error          any         //
	TextParams     *gjson.Json // error 的参数：失败原因存翻译编码，读出时按查看人的语言渲染
	RetryCount     any         //
	CreatedAt      *gtime.Time //
	QueuedAt       *gtime.Time // 开始等待处理的时间；人工重试或重新申请清理时更新，用于计算积压时长
	ProcessedAt    *gtime.Time //
	PurgeRequested any         // 已请求永久删除；对象清理成功后才移除元数据，与恢复互斥
}
