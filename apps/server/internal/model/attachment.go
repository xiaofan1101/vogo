package model

import "mime/multipart"

type AttachmentListInput struct {
	Page     int
	PageSize int
	Name     string
	Ext      string
	Driver   string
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
	CreatedAt string
}

type AttachmentListOutput struct {
	Items []AttachmentItem
	Total int
}

type AttachmentUploadInput struct {
	File *multipart.FileHeader
}

type AttachmentSignURLOutput struct {
	URL       string
	ExpiresAt int64
}

type AttachmentDownloadOutput struct {
	Path string
}

// AttachmentUsageOutput 是当前租户的附件用量与套餐存储配额，QuotaMb 为 0 表示不限。
type AttachmentUsageOutput struct {
	FileCount int64
	TotalSize int64
	QuotaMb   int64
}
