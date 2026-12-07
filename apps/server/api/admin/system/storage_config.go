package system

import "github.com/gogf/gf/v2/frame/g"

// StorageConfigItem 平台存储配置；不返回 SecretKey，hasSecret 表示是否已保存。
type StorageConfigItem struct {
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

// StorageConfigListReq 存储配置列表
type StorageConfigListReq struct {
	g.Meta `path:"/list" method:"get" tags:"存储配置" summary:"获取存储配置列表"`
}

// StorageConfigListRes 存储配置列表响应
type StorageConfigListRes struct {
	Items []StorageConfigItem `json:"items"`
}

// StorageConfigEditReq 新建或修改存储配置；secretKey 留空时保留已保存的密钥
type StorageConfigEditReq struct {
	g.Meta        `path:"/edit" method:"post" tags:"存储配置" summary:"新建或修改存储配置" transaction:"service"`
	Id            int64  `json:"id"`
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

// StorageConfigEditRes 新建或修改存储配置响应
type StorageConfigEditRes struct {
	Id int64 `json:"id,string"`
}

// StorageConfigDefaultReq 指定新上传使用的存储配置
type StorageConfigDefaultReq struct {
	g.Meta `path:"/default" method:"post" tags:"存储配置" summary:"设为默认存储配置" transaction:"service"`
	Id     int64 `json:"id" v:"required#storage.config_required"`
}

// StorageConfigDefaultRes 设为默认存储配置响应
type StorageConfigDefaultRes struct{}

// StorageConfigDeleteReq 删除从未被附件使用的存储配置
type StorageConfigDeleteReq struct {
	g.Meta `path:"/delete" method:"post" tags:"存储配置" summary:"删除存储配置"`
	Id     int64 `json:"id" v:"required#storage.config_required"`
}

// StorageConfigDeleteRes 删除存储配置响应
type StorageConfigDeleteRes struct{}

// StorageConfigTestReq 写入并删除探测文件，检查存储是否可用
type StorageConfigTestReq struct {
	g.Meta `path:"/test" method:"post" tags:"存储配置" summary:"测试存储连通性" transaction:"service"`
	Id     int64 `json:"id" v:"required#storage.config_required"`
}

// StorageConfigUsageReq 各存储配置保存的文件数与大小
type StorageConfigUsageReq struct {
	g.Meta `path:"/usage" method:"get" tags:"存储配置" summary:"按存储配置统计文件" transaction:"service"`
}

// StorageConfigUsageItem 一个存储配置在全部租户下保存的文件数与大小，含回收站里的文件
type StorageConfigUsageItem struct {
	ConfigId  int64 `json:"configId,string"`
	FileCount int64 `json:"fileCount"`
	TotalSize int64 `json:"totalSize"`
}

// StorageConfigUsageRes 存储配置文件统计响应
type StorageConfigUsageRes struct {
	Items []StorageConfigUsageItem `json:"items"`
}

// StorageConfigMigrateReq 把源配置下的全部文件迁到目标配置
type StorageConfigMigrateReq struct {
	g.Meta   `path:"/migrate" method:"post" tags:"存储配置" summary:"开始存储迁移" transaction:"service"`
	SourceId int64 `json:"sourceId" v:"required#storage.migration_source_required"`
	TargetId int64 `json:"targetId" v:"required#storage.migration_target_required"`
}

// StorageConfigMigrateRes 开始存储迁移响应
type StorageConfigMigrateRes struct {
	Id int64 `json:"id,string"`
}

// StorageMigrationStopReq 停止进行中的存储迁移；已迁移的文件保持在目标存储
type StorageMigrationStopReq struct {
	g.Meta `path:"/migrations/stop" method:"post" tags:"存储配置" summary:"停止存储迁移"`
	Id     int64 `json:"id" v:"required#storage.migration_required"`
}

// StorageMigrationStopRes 停止存储迁移响应
type StorageMigrationStopRes struct{}

// StorageMigrationListReq 最近的存储迁移
type StorageMigrationListReq struct {
	g.Meta `path:"/migrations" method:"get" tags:"存储配置" summary:"获取存储迁移进度"`
}

// StorageMigrationItem 一次存储迁移的进度；源对象保留。status 为 running、done 或 stopped，
// lastError 是最近一次失败或停止的原因
type StorageMigrationItem struct {
	Id             int64  `json:"id,string"`
	SourceConfigId int64  `json:"sourceConfigId,string"`
	TargetConfigId int64  `json:"targetConfigId,string"`
	Status         string `json:"status"`
	TotalCount     int    `json:"totalCount"`
	MigratedCount  int    `json:"migratedCount"`
	FailedCount    int    `json:"failedCount"`
	LastError      string `json:"lastError"`
	CreatedAt      string `json:"createdAt"`
	FinishedAt     string `json:"finishedAt"`
}

// StorageMigrationListRes 存储迁移进度响应
type StorageMigrationListRes struct {
	Items []StorageMigrationItem `json:"items"`
}

// StorageConfigTestRes 测试存储连通性响应
type StorageConfigTestRes struct{}
