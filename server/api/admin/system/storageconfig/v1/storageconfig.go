package v1

// Item 平台存储配置；不返回 SecretKey，hasSecret 表示是否已保存。
type Item struct {
	Id            int64  `json:"id,string"`
	Name          string `json:"name"`
	Driver        string `json:"driver"`
	LocalPath     string `json:"localPath"`
	Endpoint      string `json:"endpoint"`
	Bucket        string `json:"bucket"`
	Region        string `json:"region"`
	PublicBaseUrl string `json:"publicBaseUrl"`
	AccessKey     string `json:"accessKey"`
	HasSecret     bool   `json:"hasSecret"`
	IsDefault     bool   `json:"isDefault"`
	Status        int    `json:"status"`
	// InUse 为 true 时已有附件使用，只能停用，不能删除或修改存储位置。
	InUse     bool   `json:"inUse"`
	Remark    string `json:"remark"`
	UpdatedAt string `json:"updatedAt"`
}

// UsageItem 一个存储配置在全部租户下保存的文件数与大小，含回收站里的文件
type UsageItem struct {
	ConfigId  int64 `json:"configId,string"`
	FileCount int64 `json:"fileCount"`
	TotalSize int64 `json:"totalSize"`
}

type Fields struct {
	Name          string `json:"name" v:"required|max-length:64#storage.name_required|storage.name_too_long"`
	Driver        string `json:"driver" v:"required|in:local,s3,minio,oss,cos,us3#storage.driver_required|storage.driver_invalid"`
	LocalPath     string `json:"localPath" v:"max-length:255#storage.local_path_too_long"`
	Endpoint      string `json:"endpoint" v:"max-length:255#storage.endpoint_too_long"`
	Bucket        string `json:"bucket" v:"max-length:128#storage.bucket_too_long"`
	Region        string `json:"region" v:"max-length:64#storage.region_too_long"`
	PublicBaseUrl string `json:"publicBaseUrl" v:"max-length:255#storage.public_base_url_too_long"`
	AccessKey     string `json:"accessKey" v:"max-length:255#storage.access_key_too_long"`
	SecretKey     string `json:"secretKey" v:"max-length:255#storage.secret_key_too_long"`
	Status        int    `json:"status" d:"1" v:"in:1,2#common.status_invalid"`
	Remark        string `json:"remark" v:"max-length:255#storage.remark_too_long"`
}
