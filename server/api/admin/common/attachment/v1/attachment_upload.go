package v1

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
)

// UploadReq 附件上传请求
type UploadReq struct {
	g.Meta `path:"/upload" method:"post" tags:"文件管理" summary:"上传附件" transaction:"service"`
	File   *ghttp.UploadFile `json:"file" type:"file" v:"required#upload.file_required" dc:"上传文件；存储驱动和对象路径由服务端配置生成"`
}

// UploadRes 附件上传响应
type UploadRes struct {
	Id int64 `json:"id,string"`
}
