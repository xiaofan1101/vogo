package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// ChunkBeginReq 开始或继续大文件分片上传。同一用户的同一文件（名称、大小、修改时间、第 0 片哈希都相同）还在上传或
// 合并时返回原来的续传记录和已收到的分片，浏览器只补传缺的分片。
type ChunkBeginReq struct {
	g.Meta `path:"/chunk/begin" method:"post" tags:"文件管理" summary:"开始或继续分片上传" transaction:"service"`
	Name   string `json:"name" v:"required|max-length:255#attachment.name_required|attachment.name_too_long"`
	Size   int64  `json:"size" v:"required|min:1#upload.chunk_file_invalid|upload.chunk_file_invalid"`
	// LastModified 是浏览器报告的文件修改时间（毫秒）；HeadSha256 是第 0 片的 SHA-256（小写十六进制）。
	LastModified int64  `json:"lastModified" v:"min:0#upload.chunk_file_invalid"`
	HeadSha256   string `json:"headSha256" v:"required|length:64,64|regex:^[0-9a-f]{64}$#upload.chunk_file_invalid|upload.chunk_file_invalid|upload.chunk_file_invalid"`
}

// ChunkBeginRes 开始或继续分片上传响应
type ChunkBeginRes struct {
	ChunkState
}
