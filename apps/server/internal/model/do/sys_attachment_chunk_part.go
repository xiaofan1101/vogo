// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// SysAttachmentChunkPart is the golang structure of table sys_attachment_chunk_part for DAO operations like Where/Data.
type SysAttachmentChunkPart struct {
	g.Meta     `orm:"table:sys_attachment_chunk_part, do:true"`
	Id         any         //
	TenantId   any         //
	UploadId   any         // 所属续传记录 sys_attachment_chunk_upload.id（强关系）
	ChunkIndex any         // 分片序号，从 0 开始；对象存储的分片编号为序号加 1
	Size       any         //
	Etag       any         // 对象存储返回的分片 ETag，合并时按序提交；本地存储为空
	CreatedAt  *gtime.Time //
	UpdatedAt  *gtime.Time //
}
