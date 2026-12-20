package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// DownloadReq 下载租户备份请求
type DownloadReq struct {
	g.Meta `path:"/download" method:"get" tags:"租户备份" summary:"下载租户备份文件" transaction:"service"`
	Id     string `json:"id" v:"required|max-length:32#backup.id_required|backup.id_too_long"`
}

// DownloadRes 下载租户备份响应：文件在本地时直接返回文件内容（没有这个 JSON）；
// 在对象存储里时返回 300 秒有效的签名地址，前端在浏览器里直接打开它下载。
type DownloadRes struct {
	Url      string `json:"url"`
	FileName string `json:"fileName"`
}
