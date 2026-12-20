package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// ChunkMergeReq 分片收齐后开始合并（后台执行），随后轮询状态。
type ChunkMergeReq struct {
	g.Meta   `path:"/chunk/merge" method:"post" tags:"文件管理" summary:"合并分片" transaction:"service"`
	UploadId int64 `json:"uploadId" v:"required#upload.chunk_upload_not_found"`
}

// ChunkMergeRes 合并分片响应
type ChunkMergeRes struct {
	ChunkState
}
