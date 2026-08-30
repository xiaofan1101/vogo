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
