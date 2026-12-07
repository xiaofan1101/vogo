// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// SysAttachmentChunkPart is the golang structure for table sys_attachment_chunk_part.
type SysAttachmentChunkPart struct {
	Id         int64       `json:"id"          orm:"id"          description:""`
	TenantId   string      `json:"tenant_id"   orm:"tenant_id"   description:""`
	UploadId   int64       `json:"upload_id"   orm:"upload_id"   description:"所属续传记录 sys_attachment_chunk_upload.id（强关系）"`
	ChunkIndex int         `json:"chunk_index" orm:"chunk_index" description:"分片序号，从 0 开始；对象存储的分片编号为序号加 1"`
	Size       int64       `json:"size"        orm:"size"        description:""`
	Etag       string      `json:"etag"        orm:"etag"        description:"对象存储返回的分片 ETag，合并时按序提交；本地存储为空"`
	CreatedAt  *gtime.Time `json:"created_at"  orm:"created_at"  description:""`
	UpdatedAt  *gtime.Time `json:"updated_at"  orm:"updated_at"  description:""`
}
