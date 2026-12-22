package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// MigrateReq 把源配置下的全部文件迁到目标配置
type MigrateReq struct {
	g.Meta   `path:"/migrate" method:"post" tags:"存储配置" summary:"开始存储迁移" transaction:"service"`
	SourceId int64 `json:"sourceId" v:"required#storage.migration_source_required"`
	TargetId int64 `json:"targetId" v:"required#storage.migration_target_required"`
}

// MigrateRes 开始存储迁移响应
type MigrateRes struct {
	Id int64 `json:"id,string"`
}
