package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// RenameReq 重命名附件请求；只改下载时使用的文件名，后缀不能改
type RenameReq struct {
	g.Meta `path:"/rename" method:"post" tags:"文件管理" summary:"重命名附件"`
	Id     int64  `json:"id" v:"required#attachment.id_required"`
	Name   string `json:"name" v:"required|max-length:255#attachment.name_required|attachment.name_too_long"`
}

// RenameRes 重命名附件响应
type RenameRes struct{}
