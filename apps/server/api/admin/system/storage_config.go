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
	Name          string `json:"name" v:"required#请填写配置名称"`
	Driver        string `json:"driver" v:"required|in:local,s3,minio,oss#请选择存储驱动|存储驱动无效"`
	LocalPath     string `json:"localPath"`
	Endpoint      string `json:"endpoint"`
	Bucket        string `json:"bucket"`
	Region        string `json:"region"`
	PublicBaseUrl string `json:"publicBaseUrl"`
	AccessKey     string `json:"accessKey"`
	SecretKey     string `json:"secretKey"`
	Status        int    `json:"status" d:"1" v:"in:1,2#状态值无效"`
	Remark        string `json:"remark" v:"max-length:255#备注不能超过255个字符"`
}

// StorageConfigEditRes 新建或修改存储配置响应
type StorageConfigEditRes struct {
	Id int64 `json:"id,string"`
}

// StorageConfigDefaultReq 指定新上传使用的存储配置
type StorageConfigDefaultReq struct {
	g.Meta `path:"/default" method:"post" tags:"存储配置" summary:"设为默认存储配置" transaction:"service"`
	Id     int64 `json:"id" v:"required#请选择存储配置"`
}

// StorageConfigDefaultRes 设为默认存储配置响应
type StorageConfigDefaultRes struct{}

// StorageConfigDeleteReq 删除从未被附件使用的存储配置
type StorageConfigDeleteReq struct {
	g.Meta `path:"/delete" method:"post" tags:"存储配置" summary:"删除存储配置"`
	Id     int64 `json:"id" v:"required#请选择存储配置"`
}

// StorageConfigDeleteRes 删除存储配置响应
type StorageConfigDeleteRes struct{}

// StorageConfigTestReq 写入并删除探测文件，检查存储是否可用
type StorageConfigTestReq struct {
	g.Meta `path:"/test" method:"post" tags:"存储配置" summary:"测试存储连通性" transaction:"service"`
	Id     int64 `json:"id" v:"required#请选择存储配置"`
}

// StorageConfigTestRes 测试存储连通性响应
type StorageConfigTestRes struct{}
