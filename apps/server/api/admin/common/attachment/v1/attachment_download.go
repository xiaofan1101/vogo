package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// DownloadReq 打包下载附件请求，响应为 zip 文件
type DownloadReq struct {
	g.Meta `path:"/download" method:"get" tags:"文件管理" summary:"打包下载附件" transaction:"service"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#attachment.download_required|common.batch_limit"`
}

// DownloadRes 打包下载附件响应
type DownloadRes struct{}
