package v1

import "github.com/gogf/gf/v2/frame/g"

type OpsOverviewReq struct {
	g.Meta `path:"/overview" method:"get" tags:"运维管理" summary:"获取运维总览"`
}

type OpsOverviewRes struct {
	Statuses      []OpsStatusItem  `json:"statuses"`
	RecentCronLog []OpsCronLogItem `json:"recentCronLog"`
}

type OpsHealthReq struct {
	g.Meta `path:"/health" method:"get" tags:"运维管理" summary:"获取健康检查"`
}

type OpsHealthRes struct {
	Statuses []OpsStatusItem `json:"statuses"`
}

type OpsStatusItem struct {
	Name    string `json:"name"`
	Status  string `json:"status"`
	Message string `json:"message"`
}

type OpsCronLogListReq struct {
	g.Meta   `path:"/cron-log/list" method:"get" tags:"运维管理" summary:"获取定时任务日志"`
	Page     int    `json:"page" d:"1" v:"min:1"`
	PageSize int    `json:"pageSize" d:"10" v:"min:1|max:100"`
	Status   int    `json:"status"`
	TaskName string `json:"taskName"`
}

type OpsCronLogListRes struct {
	Items []OpsCronLogItem `json:"items"`
	Total int              `json:"total"`
}

type OpsCronLogItem struct {
	Id           int64  `json:"id"`
	TenantId     string `json:"tenantId"`
	TaskName     string `json:"taskName"`
	InvokeTarget string `json:"invokeTarget"`
	Status       int    `json:"status"`
	Error        string `json:"error"`
	Duration     int    `json:"duration"`
	StartedAt    string `json:"startedAt"`
	FinishedAt   string `json:"finishedAt"`
}

type OpsMigrationListReq struct {
	g.Meta   `path:"/migration/list" method:"get" tags:"运维管理" summary:"获取租户迁移状态"`
	Page     int    `json:"page" d:"1" v:"min:1"`
	PageSize int    `json:"pageSize" d:"20" v:"min:1|max:100"`
	Status   string `json:"status"`
	TenantId string `json:"tenantId"`
}

type OpsMigrationListRes struct {
	Items []OpsMigrationItem `json:"items"`
	Total int                `json:"total"`
}

type OpsMigrationItem struct {
	TenantId   string `json:"tenantId"`
	SchemaName string `json:"schemaName"`
	Version    string `json:"version"`
	Status     string `json:"status"`
	Error      string `json:"error"`
	AppliedAt  string `json:"appliedAt"`
	UpdatedAt  string `json:"updatedAt"`
}

type OpsStorageReq struct {
	g.Meta `path:"/storage" method:"get" tags:"运维管理" summary:"获取存储状态"`
}

type OpsStorageRes struct {
	Driver       string `json:"driver"`
	FileCount    int64  `json:"fileCount"`
	TotalSize    int64  `json:"totalSize"`
	PublicPrefix string `json:"publicPrefix"`
}
