package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// ChunkCancelReq 取消分片上传：删除已上传的分片和续传记录；合并中不能取消。
type ChunkCancelReq struct {
	g.Meta   `path:"/chunk/cancel" method:"post" tags:"文件管理" summary:"取消分片上传" transaction:"service"`
	UploadId int64 `json:"uploadId" v:"required#upload.chunk_upload_not_found"`
}

// ChunkCancelRes 取消分片上传响应
type ChunkCancelRes struct{}
