package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// ChunkProgressReq 查询续传记录状态
type ChunkProgressReq struct {
	g.Meta   `path:"/chunk/progress" method:"get" tags:"文件管理" summary:"查询分片上传状态" transaction:"service"`
	UploadId int64 `json:"uploadId" v:"required#upload.chunk_upload_not_found"`
}

// ChunkProgressRes 查询分片上传状态响应
type ChunkProgressRes struct {
	ChunkState
}
