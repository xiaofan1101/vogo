package monitor

import "github.com/gogf/gf/v2/frame/g"

type SystemCronLogListReq struct {
	g.Meta   `path:"/cron-log/list" method:"get" tags:"系统管理" summary:"获取定时任务日志"`
	Page     int    `json:"page" d:"1" v:"min:1"`
	PageSize int    `json:"pageSize" d:"10" v:"min:1|max:100"`
	Status   int    `json:"status" d:"-1"`
	TaskName string `json:"taskName"`
}

type SystemCronLogListRes struct {
	Items []SystemCronLogItem `json:"items"`
	Total int                 `json:"total"`
}

type SystemCronLogItem struct {
	Id           int64  `json:"id,string"`
	TenantId     string `json:"tenantId"`
	TaskName     string `json:"taskName"`
	InvokeTarget string `json:"invokeTarget"`
	Status       int    `json:"status"`
	Error        string `json:"error"`
	Duration     int    `json:"duration"`
	StartedAt    string `json:"startedAt"`
	FinishedAt   string `json:"finishedAt"`
	RetryOf      int64  `json:"retryOf,string"`
}

type SystemCronLogDetailReq struct {
	g.Meta `path:"/cron-log/detail" method:"get" tags:"系统管理" summary:"获取定时任务日志详情"`
	Id     int64 `json:"id" v:"required#日志ID不能为空"`
}

type SystemCronLogDetailRes struct {
	Item SystemCronLogItem `json:"item"`
}

type SystemCronLogRetryReq struct {
	g.Meta `path:"/cron-log/retry" method:"post" tags:"系统管理" summary:"重试失败的定时任务"`
	Id     int64 `json:"id" v:"required#日志ID不能为空"`
}

type SystemCronLogRetryRes struct{}

type SystemCronLogClearReq struct {
	g.Meta `path:"/cron-log/clear" method:"post" tags:"系统管理" summary:"清理定时任务日志"`
	Ids    []int64 `json:"ids"`
}

type SystemCronLogClearRes struct{}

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
	Driver       string `json:"driver"`
	FileCount    int64  `json:"fileCount"`
	TotalSize    int64  `json:"totalSize"`
	PublicPrefix string `json:"publicPrefix"`
}
