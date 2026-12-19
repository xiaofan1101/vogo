package tenant

import "github.com/gogf/gf/v2/frame/g"

// TenantDataExportListReq 本租户数据导出记录列表请求
type TenantDataExportListReq struct {
	g.Meta        `path:"/list" method:"get" tags:"数据导出" summary:"获取本租户的数据导出记录"`
	SortBy        string `json:"sortBy" v:"max-length:64#list_filter.order_invalid"`
	SortDirection string `json:"sortDirection" v:"max-length:4#list_filter.order_invalid"`
	Page          int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize      int    `json:"pageSize" d:"10" v:"min:1|max:50#common.page_size_too_small|common.page_size_max_50"`
}

// TenantDataExportListRes 本租户数据导出记录列表响应
type TenantDataExportListRes struct {
	Items []TenantDataExportItem `json:"items"`
	Total int                    `json:"total"`
	// RetentionDays 是导出文件的保留天数（系统参数 export.retentionDays，1～90），页面说明里展示。
	RetentionDays int `json:"retentionDays"`
}

// TenantDataExportItem 数据导出记录
type TenantDataExportItem struct {
	Id string `json:"id"`
	// Status 为 queued/running/success/failed/expired；成功但已过保留期的记录也返回 expired。
	Status        string `json:"status"`
	Size          int64  `json:"size"`
	Error         string `json:"error"`
	CreatedBy     int64  `json:"createdBy,string"`
	CreatedByName string `json:"createdByName"`
	CreatedAt     string `json:"createdAt"`
	FinishedAt    string `json:"finishedAt"`
	ExpiresAt     string `json:"expiresAt"`
	// Downloadable 表示当前可以下载：已成功且未过保留期。
	Downloadable bool `json:"downloadable"`
}

// TenantDataExportCreateReq 创建本租户全量数据导出请求
type TenantDataExportCreateReq struct {
	g.Meta `path:"/create" method:"post" tags:"数据导出" summary:"导出本租户全部数据" transaction:"service"`
}

// TenantDataExportCreateRes 创建本租户全量数据导出响应
type TenantDataExportCreateRes struct {
	Id     string `json:"id"`
	Status string `json:"status"`
}

// TenantDataExportDownloadReq 下载本租户数据导出文件请求
type TenantDataExportDownloadReq struct {
	g.Meta `path:"/download" method:"get" tags:"数据导出" summary:"下载本租户数据导出文件" transaction:"service"`
	Id     string `json:"id" v:"required|max-length:32#backup.export_id_required|backup.export_id_too_long"`
}

// TenantDataExportDownloadRes 下载本租户数据导出文件响应：文件在本地时直接返回文件内容（没有这个 JSON）；
// 在对象存储里时返回 300 秒有效的签名地址，前端在浏览器里直接打开它下载。
type TenantDataExportDownloadRes struct {
	Url      string `json:"url"`
	FileName string `json:"fileName"`
}
