package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// SyncPreviewReq 套餐同步预览请求
type SyncPreviewReq struct {
	g.Meta `path:"/sync-preview" method:"get" tags:"套餐管理" summary:"预览套餐同步影响"`
	Id     string `json:"id" v:"required|max-length:32#tenant.package_id_required|tenant.package_id_too_long"`
}

// SyncPreviewRes 套餐同步预览响应
type SyncPreviewRes struct {
	PackageId      string  `json:"packageId"`
	PackageVersion int     `json:"packageVersion"`
	TenantCount    int     `json:"tenantCount"`
	MenuCount      int     `json:"menuCount"`
	MenuIds        []int64 `json:"menuIds"`
}
