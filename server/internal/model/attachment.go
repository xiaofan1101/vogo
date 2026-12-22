package model

import (
	"mime/multipart"

	"github.com/gogf/gf/v2/os/gtime"
)

type AttachmentListInput struct {
	Page        int
	PageSize    int
	Name        string
	Ext         string
	Driver      string
	Uploader    string
	CreatedFrom string
	CreatedTo   string
}

type AttachmentItem struct {
	Id        int64
	Name      string
	Size      int64
	Ext       string
	MimeType  string
	Driver    string
	Status    int
	CreatedBy int64
	CreatedAt *gtime.Time
	// CreatedByName 优先显示上传人姓名，没有姓名时显示用户名。
	CreatedByName string
	// ThumbnailUrl 是图片的短期预览链接，其他类型为空。
	ThumbnailUrl string
	// StorageConfigName 是文件所在的存储配置，只对平台显示。
	StorageConfigName string
}

// AttachmentReference 是引用附件的一类业务记录，RecordIds 最多列出前 20 条。
type AttachmentReference struct {
	Table     string
	Column    string
	Count     int
	RecordIds []int64
}

type AttachmentListOutput struct {
	Items       []AttachmentItem
	Total       int
	TotalCapped bool
}

type AttachmentUploadInput struct {
	File *multipart.FileHeader
}

// AttachmentChunkStartInput 是开始或继续大文件分片上传的文件信息；同一用户的同一文件（名称、大小、修改时间、第 0 片哈希都相同）
// 还在上传或合并时继续用原来的续传记录。
type AttachmentChunkStartInput struct {
	Name         string
	Size         int64
	LastModified int64
	HeadSHA256   string
}

// AttachmentChunkInput 是续传记录的一片。
type AttachmentChunkInput struct {
	UploadID int64
	Index    int
	File     *multipart.FileHeader
}

// AttachmentChunkState 是续传记录的当前状态：上传中时列出已收到的分片序号，完成后给出附件 ID，失败时给出原因。
type AttachmentChunkState struct {
	UploadID       int64
	ChunkSize      int64
	ChunkCount     int
	ReceivedChunks []int
	Status         string
	AttachmentID   int64
	Error          string
}

type AttachmentSignURLOutput struct {
	Name      string
	URL       string
	ExpiresAt int64
}

// AttachmentDownloadOutput 是本地附件的文件路径与响应头：预览安全类型时按原类型内联打开，其余下载并保留原文件名。
type AttachmentDownloadOutput struct {
	Path        string
	Disposition string
	ContentType string
}

// AttachmentUsageOutput 是当前租户的附件用量与套餐存储配额，QuotaMb 为 0 表示不限。
type AttachmentUsageOutput struct {
	FileCount int64
	TotalSize int64
	QuotaMb   int64
	// MaxSizeMb、AllowedExt 是当前生效的上传限制，供前端上传前预检；AllowedExt 为空表示不限后缀。
	MaxSizeMb  int64
	AllowedExt []string
}

// StorageConfigItem 是平台存储配置；不返回 SecretKey，HasSecret 表示是否已保存。
type StorageConfigItem struct {
	Id            int64
	Name          string
	Driver        string
	LocalPath     string
	Endpoint      string
	Bucket        string
	Region        string
	PublicBaseUrl string
	AccessKey     string
	HasSecret     bool
	IsDefault     bool
	Status        int
	InUse         bool
	Remark        string
	UpdatedAt     string
}

// StorageConfigUsage 一个存储配置在全部租户下保存的文件数与大小，含回收站里的文件。
type StorageConfigUsage struct {
	ConfigId  int64
	FileCount int64
	TotalSize int64
}

// StorageMigrationItem 一次存储迁移的进度。
type StorageMigrationItem struct {
	Id             int64
	SourceConfigId int64
	TargetConfigId int64
	Status         string
	TotalCount     int
	MigratedCount  int
	FailedCount    int
	LastError      string
	CreatedAt      string
	FinishedAt     string
}

// StorageConfigCreateInput 新建或修改存储配置；SecretKey 留空时保留已保存的密钥。
type StorageConfigCreateInput struct {
	Name          string
	Driver        string
	LocalPath     string
	Endpoint      string
	Bucket        string
	Region        string
	PublicBaseUrl string
	AccessKey     string
	SecretKey     string
	Status        int
	Remark        string
}

type StorageConfigUpdateInput struct {
	Id int64
	StorageConfigCreateInput
}
