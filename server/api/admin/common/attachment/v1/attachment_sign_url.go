package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// SignUrlReq 附件临时访问地址请求
type SignUrlReq struct {
	g.Meta `path:"/sign-url" method:"get" tags:"文件管理" summary:"获取附件临时访问地址" transaction:"service"`
	Id     int64 `json:"id" v:"required#attachment.id_required"`
	// Disposition 为 inline 时预览图片和 PDF，其余类型及 attachment 下载并保留原文件名。
	Disposition string `json:"disposition" d:"attachment" v:"in:inline,attachment#attachment.disposition_invalid"`
}

// SignUrlRes 附件临时访问地址响应
type SignUrlRes struct {
	Url       string `json:"url"`
	ExpiresAt int64  `json:"expiresAt"`
}
