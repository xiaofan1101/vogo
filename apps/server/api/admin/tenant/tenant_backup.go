package tenant

import "github.com/gogf/gf/v2/frame/g"

// TenantBackupListReq 租户备份列表请求
type TenantBackupListReq struct {
	Filters  string `json:"filters" v:"max-length:8192" dc:"额外筛选条件 JSON；仅接受对应列表支持的字段，条件之间为 AND"`
	g.Meta   `path:"/list" method:"get" tags:"租户备份" summary:"获取租户备份列表"`
	Page     int    `json:"page" d:"1" v:"min:1"`
	PageSize int    `json:"pageSize" d:"10" v:"min:1|max:100"`
	TenantId string `json:"tenantId" v:"max-length:32#租户ID不能超过32个字符"`
	Status   string `json:"status" v:"max-length:16#备份状态不能超过16个字符"`
	Type     string `json:"type" v:"max-length:16#备份类型不能超过16个字符"`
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
}

// TenantBackupExportReq 导出租户备份请求
type TenantBackupExportReq struct {
	g.Meta   `path:"/export" method:"post" tags:"租户备份" summary:"导出租户备份" transaction:"service"`
	TenantId string `json:"tenantId" v:"required|max-length:32#租户ID不能为空|租户ID不能超过32个字符"`
	Remark   string `json:"remark" v:"max-length:500#备注不能超过500个字符"`
}

// TenantBackupExportRes 导出租户备份响应
type TenantBackupExportRes struct {
	Id     string `json:"id"`
	Size   int64  `json:"size"`
	Status string `json:"status"`
}

// TenantBackupRestoreReq 恢复租户备份请求
type TenantBackupRestoreReq struct {
	g.Meta   `path:"/restore" method:"post" tags:"租户备份" summary:"恢复租户备份" transaction:"service"`
	Id       string `json:"id" v:"required|max-length:32#备份ID不能为空|备份ID不能超过32个字符"`
	TenantId string `json:"tenantId" v:"max-length:32#租户ID不能超过32个字符"`
	Name     string `json:"name" v:"max-length:100#租户名称不能超过100个字符"`
}

// TenantBackupRestoreRes 恢复租户备份响应
type TenantBackupRestoreRes struct {
	TenantId string `json:"tenantId"`
}

// TenantBackupDownloadReq 下载租户备份请求
type TenantBackupDownloadReq struct {
	g.Meta `path:"/download" method:"get" tags:"租户备份" summary:"下载租户备份文件" transaction:"service"`
	Id     string `json:"id" v:"required|max-length:32#备份ID不能为空|备份ID不能超过32个字符"`
}

// TenantBackupDownloadRes 下载租户备份响应：文件在本地时直接返回文件内容（没有这个 JSON）；
// 在对象存储里时返回 300 秒有效的签名地址，前端在浏览器里直接打开它下载。
type TenantBackupDownloadRes struct {
	Url      string `json:"url"`
	FileName string `json:"fileName"`
}
