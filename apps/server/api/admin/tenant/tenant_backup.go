package tenant

import "github.com/gogf/gf/v2/frame/g"

// TenantBackupListReq 租户备份列表请求
type TenantBackupListReq struct {
	Filters       string `json:"filters" v:"max-length:8192#common.filters_too_long" dc:"额外筛选条件 JSON；仅接受对应列表支持的字段，条件之间为 AND"`
	SortBy        string `json:"sortBy" v:"max-length:64#list_filter.order_invalid"`
	SortDirection string `json:"sortDirection" v:"max-length:4#list_filter.order_invalid"`
	g.Meta        `path:"/list" method:"get" tags:"租户备份" summary:"获取租户备份列表"`
	Page          int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize      int    `json:"pageSize" d:"10" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
	TenantId      string `json:"tenantId" v:"max-length:32#common.tenant_id_too_long"`
	Status        string `json:"status" v:"max-length:16#backup.status_too_long"`
	Type          string `json:"type" v:"max-length:16#backup.type_too_long"`
}

// TenantBackupListRes 租户备份列表响应
type TenantBackupListRes struct {
	Items []TenantBackupItem `json:"items"`
	Total int                `json:"total"`
}

// TenantBackupItem 租户备份列表项
type TenantBackupItem struct {
	Id       string `json:"id"`
	TenantId string `json:"tenantId"`
	Type     string `json:"type"`
	Status   string `json:"status"`
	Driver   string `json:"driver"`
	// FileName 只是备份文件名；服务器路径和对象存储地址不返回，下载经下载接口校验权限后进行。
	FileName      string `json:"fileName"`
	Size          int64  `json:"size"`
	Error         string `json:"error"`
	Remark        string `json:"remark"`
	CreatedBy     int64  `json:"createdBy,string"`
	CreatedAt     string `json:"createdAt"`
	Attempts      int    `json:"attempts"`
	StartedAt     string `json:"startedAt"`
	FinishedAt    string `json:"finishedAt"`
	NextAttemptAt string `json:"nextAttemptAt"`
	// Restorable 为 false 时这份备份只能下载：租户的数据已清除、正在清除，或者租户号重新开通过、备份是之前那个租户的。
	Restorable bool `json:"restorable"`
}

// TenantBackupExportReq 导出租户备份请求
type TenantBackupExportReq struct {
	g.Meta   `path:"/export" method:"post" tags:"租户备份" summary:"导出租户备份" transaction:"service"`
	TenantId string `json:"tenantId" v:"required|max-length:32#common.tenant_id_required|common.tenant_id_too_long"`
	Remark   string `json:"remark" v:"max-length:500#common.remark_too_long"`
}

// TenantBackupExportRes 导出租户备份响应
type TenantBackupExportRes struct {
	Id     string `json:"id"`
	Size   int64  `json:"size"`
	Status string `json:"status"`
}

// TenantBackupRestoreReq 恢复租户备份请求：备份只能恢复回它所属的租户，没有目标租户参数。接口只登记恢复任务、让租户进入维护状态
// （只能看、不能改），由后台任务写回数据，进度在恢复任务列表里看。
type TenantBackupRestoreReq struct {
	g.Meta `path:"/restore" method:"post" tags:"租户备份" summary:"恢复租户备份" transaction:"service"`
	Id     string `json:"id" v:"required|max-length:32#backup.id_required|backup.id_too_long"`
}

// TenantBackupRestoreRes 恢复租户备份响应：登记的恢复任务，状态是 queued。
type TenantBackupRestoreRes struct {
	Id       string `json:"id"`
	TenantId string `json:"tenantId"`
	Status   string `json:"status"`
}

// TenantBackupDownloadReq 下载租户备份请求
type TenantBackupDownloadReq struct {
	g.Meta `path:"/download" method:"get" tags:"租户备份" summary:"下载租户备份文件" transaction:"service"`
	Id     string `json:"id" v:"required|max-length:32#backup.id_required|backup.id_too_long"`
}

// TenantBackupDownloadRes 下载租户备份响应：文件在本地时直接返回文件内容（没有这个 JSON）；
// 在对象存储里时返回 300 秒有效的签名地址，前端在浏览器里直接打开它下载。
type TenantBackupDownloadRes struct {
	Url      string `json:"url"`
	FileName string `json:"fileName"`
}
