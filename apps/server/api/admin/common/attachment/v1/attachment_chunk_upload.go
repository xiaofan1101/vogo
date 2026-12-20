package v1

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
)

// ChunkUploadReq 上传一片；index 从 0 开始，先传第 0 片。
type ChunkUploadReq struct {
	g.Meta   `path:"/chunk/upload" method:"post" tags:"文件管理" summary:"上传分片" transaction:"service"`
	UploadId int64             `json:"uploadId" v:"required#upload.chunk_upload_not_found"`
	Index    int               `json:"index" v:"min:0#upload.chunk_index_invalid"`
	File     *ghttp.UploadFile `json:"file" type:"file" v:"required#upload.file_required" dc:"分片内容，大小必须与开始上传时约定的一致"`
}

// ChunkUploadRes 上传分片响应
type ChunkUploadRes struct{}
