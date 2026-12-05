package common

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
)

// AttachmentListReq 附件列表请求
type AttachmentListReq struct {
	g.Meta   `path:"/list" method:"get" tags:"文件管理" summary:"获取附件列表" transaction:"service"`
	Page     int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize int    `json:"pageSize" d:"10" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
	Name     string `json:"name" v:"max-length:255#attachment.name_too_long"`
	Ext      string `json:"ext" v:"max-length:32#attachment.ext_too_long"`
	Driver   string `json:"driver" v:"max-length:32#attachment.driver_too_long"`
	// Uploader 按上传人用户名或姓名筛选；CreatedFrom、CreatedTo 按上传时间筛选。
	Uploader    string `json:"uploader" v:"max-length:64#attachment.uploader_too_long"`
	CreatedFrom string `json:"createdFrom" v:"max-length:40#common.created_from_invalid"`
	CreatedTo   string `json:"createdTo" v:"max-length:40#common.created_to_invalid"`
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
	// MaxSizeMb、AllowedExt 是当前生效的上传限制，AllowedExt 为空表示不限后缀。
	MaxSizeMb  int64    `json:"maxSizeMb"`
	AllowedExt []string `json:"allowedExt"`
}

// AttachmentSignUrlReq 附件临时访问地址请求
type AttachmentSignUrlReq struct {
	g.Meta `path:"/sign-url" method:"get" tags:"文件管理" summary:"获取附件临时访问地址" transaction:"service"`
	Id     int64 `json:"id" v:"required#attachment.id_required"`
	// Disposition 为 inline 时预览图片和 PDF，其余类型及 attachment 下载并保留原文件名。
	Disposition string `json:"disposition" d:"attachment" v:"in:inline,attachment#attachment.disposition_invalid"`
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
	// CreatedByName 是上传人；ThumbnailUrl 是图片的短期预览链接。
	CreatedByName string `json:"createdByName"`
	ThumbnailUrl  string `json:"thumbnailUrl"`
	// StorageConfigName 是文件所在的存储配置，只对平台返回。
	StorageConfigName string `json:"storageConfigName"`
}

// AttachmentReferencesReq 查看附件被哪些业务记录引用
type AttachmentReferencesReq struct {
	g.Meta `path:"/references" method:"get" tags:"文件管理" summary:"查看附件引用"`
	Id     int64 `json:"id" v:"required#attachment.id_required"`
}

// AttachmentReference 一类引用附件的业务记录，recordIds 最多列出前 20 条
type AttachmentReference struct {
	Table     string   `json:"table"`
	Column    string   `json:"column"`
	Count     int      `json:"count"`
	RecordIds []string `json:"recordIds"`
}

// AttachmentReferencesRes 附件引用
type AttachmentReferencesRes struct {
	Items []AttachmentReference `json:"items"`
}

// AttachmentDeleteReq 附件删除请求
type AttachmentDeleteReq struct {
	g.Meta `path:"/delete" method:"post" tags:"文件管理" summary:"删除附件"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#attachment.delete_required|common.batch_limit"`
}

// AttachmentDeleteRes 附件删除响应
type AttachmentDeleteRes struct{}

// AttachmentRenameReq 重命名附件请求；只改下载时使用的文件名，后缀不能改
type AttachmentRenameReq struct {
	g.Meta `path:"/rename" method:"post" tags:"文件管理" summary:"重命名附件"`
	Id     int64  `json:"id" v:"required#attachment.id_required"`
	Name   string `json:"name" v:"required|max-length:255#attachment.name_required|attachment.name_too_long"`
}

// AttachmentRenameRes 重命名附件响应
type AttachmentRenameRes struct{}

// AttachmentDownloadReq 打包下载附件请求，响应为 zip 文件
type AttachmentDownloadReq struct {
	g.Meta `path:"/download" method:"get" tags:"文件管理" summary:"打包下载附件" transaction:"service"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#attachment.download_required|common.batch_limit"`
}

// AttachmentDownloadRes 打包下载附件响应
type AttachmentDownloadRes struct{}

// AttachmentUploadReq 附件上传请求
type AttachmentUploadReq struct {
	g.Meta `path:"/upload" method:"post" tags:"文件管理" summary:"上传附件" transaction:"service"`
	File   *ghttp.UploadFile `json:"file" type:"file" v:"required#upload.file_required" dc:"上传文件；存储驱动和对象路径由服务端配置生成"`
}

// AttachmentUploadRes 附件上传响应
type AttachmentUploadRes struct {
	Id int64 `json:"id,string"`
}
