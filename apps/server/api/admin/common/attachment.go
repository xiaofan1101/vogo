package common

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
)

// AttachmentListReq 附件列表请求
type AttachmentListReq struct {
	g.Meta   `path:"/list" method:"get" tags:"文件管理" summary:"获取附件列表"`
	Page     int    `json:"page" d:"1" v:"min:1"`
	PageSize int    `json:"pageSize" d:"10" v:"min:1|max:100"`
	Name     string `json:"name"`
	Ext      string `json:"ext"`
	Driver   string `json:"driver"`
}

// AttachmentListRes 附件列表响应
type AttachmentListRes struct {
	Items []AttachmentItem `json:"items"`
	Total int              `json:"total"`
}

// AttachmentUsageReq 当前租户附件用量请求
type AttachmentUsageReq struct {
	g.Meta `path:"/usage" method:"get" tags:"文件管理" summary:"获取附件用量与存储配额"`
}

// AttachmentUsageRes 当前租户附件用量，quotaMb 为 0 表示不限
type AttachmentUsageRes struct {
	FileCount int64 `json:"fileCount"`
	TotalSize int64 `json:"totalSize"`
	QuotaMb   int64 `json:"quotaMb"`
}

// AttachmentSignUrlReq 附件临时访问地址请求
type AttachmentSignUrlReq struct {
	g.Meta `path:"/sign-url" method:"get" tags:"文件管理" summary:"获取附件临时访问地址" transaction:"service"`
	Id     int64 `json:"id" v:"required#附件ID不能为空"`
}

// AttachmentSignUrlRes 附件临时访问地址响应
type AttachmentSignUrlRes struct {
	Url       string `json:"url"`
	ExpiresAt int64  `json:"expiresAt"`
}

// AttachmentItem 附件项
type AttachmentItem struct {
	Id        int64  `json:"id,string"`
	Name      string `json:"name"`
	Size      int64  `json:"size"`
	Ext       string `json:"ext"`
	MimeType  string `json:"mimeType"`
	Driver    string `json:"driver"`
	Status    int    `json:"status"`
	CreatedBy int64  `json:"createdBy,string"`
	CreatedAt string `json:"createdAt"`
}

// AttachmentDeleteReq 附件删除请求
type AttachmentDeleteReq struct {
	g.Meta `path:"/delete" method:"post" tags:"文件管理" summary:"删除附件"`
	Ids    []int64 `json:"ids" v:"required#请选择要删除的附件"`
}

// AttachmentDeleteRes 附件删除响应
type AttachmentDeleteRes struct{}

// AttachmentUploadReq 附件上传请求
type AttachmentUploadReq struct {
	g.Meta `path:"/upload" method:"post" tags:"文件管理" summary:"上传附件" transaction:"service"`
	File   *ghttp.UploadFile `json:"file" type:"file" v:"required#请选择要上传的文件" dc:"上传文件；存储驱动和对象路径由服务端配置生成"`
}

// AttachmentUploadRes 附件上传响应
type AttachmentUploadRes struct {
	Id int64 `json:"id,string"`
}
