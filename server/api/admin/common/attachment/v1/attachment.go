package v1

// Item 附件项
type Item struct {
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

// Reference 一类引用附件的业务记录，recordIds 最多列出前 20 条
type Reference struct {
	Table     string   `json:"table"`
	Column    string   `json:"column"`
	Count     int      `json:"count"`
	RecordIds []string `json:"recordIds"`
}

// ChunkState 是续传记录的状态：status 为 uploading（上传中，receivedChunks 是已收到的分片序号）、merging（合并中）、
// done（已登记为附件 attachmentId）、failed（失败，不能重试）；error 是最近一次合并失败的原因，上传中且有 error 时可以重试合并。
type ChunkState struct {
	UploadId       int64  `json:"uploadId,string"`
	ChunkSize      int64  `json:"chunkSize"`
	ChunkCount     int    `json:"chunkCount"`
	ReceivedChunks []int  `json:"receivedChunks"`
	Status         string `json:"status"`
	AttachmentId   int64  `json:"attachmentId,string"`
	Error          string `json:"error"`
}
