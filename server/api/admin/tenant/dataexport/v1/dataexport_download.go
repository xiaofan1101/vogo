package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// DownloadReq 下载本租户数据导出文件请求
type DownloadReq struct {
	g.Meta `path:"/download" method:"get" tags:"数据导出" summary:"下载本租户数据导出文件" transaction:"service"`
	Id     string `json:"id" v:"required|max-length:32#backup.export_id_required|backup.export_id_too_long"`
}

// DownloadRes 下载本租户数据导出文件响应：文件在本地时直接返回文件内容（没有这个 JSON）；
// 在对象存储里时返回 300 秒有效的签名地址，前端在浏览器里直接打开它下载。
type DownloadRes struct {
	Url      string `json:"url"`
	FileName string `json:"fileName"`
}
