package monitor

import "github.com/gogf/gf/v2/frame/g"

type SystemMigrationListReq struct {
	g.Meta   `path:"/migration/list" method:"get" tags:"系统管理" summary:"获取租户迁移状态"`
	Page     int    `json:"page" d:"1" v:"min:1"`
	PageSize int    `json:"pageSize" d:"20" v:"min:1|max:100"`
	Status   string `json:"status"`
	TenantId string `json:"tenantId"`
}

type SystemMigrationListRes struct {
	Items []SystemMigrationItem `json:"items"`
	Total int                   `json:"total"`
}

type SystemMigrationItem struct {
	TenantId   string `json:"tenantId"`
	SchemaName string `json:"schemaName"`
	Version    string `json:"version"`
	Status     string `json:"status"`
	Error      string `json:"error"`
	AppliedAt  string `json:"appliedAt"`
	UpdatedAt  string `json:"updatedAt"`
}

type SystemStorageReq struct {
	g.Meta `path:"/storage" method:"get" tags:"系统管理" summary:"获取存储状态"`
}

type SystemStorageRes struct {
	Driver    string `json:"driver"`
	FileCount int64  `json:"fileCount"`
	TotalSize int64  `json:"totalSize"`
}
