package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// SyncReq 套餐同步请求
type SyncReq struct {
	g.Meta        `path:"/sync" method:"post" tags:"套餐管理" summary:"同步套餐菜单到关联租户"`
	Id            string `json:"id" v:"required|max-length:32#tenant.package_id_required|tenant.package_id_too_long"`
	RemoveMissing bool   `json:"removeMissing"`
}

// SyncRes 套餐同步响应
type SyncRes struct {
	TenantCount int `json:"tenantCount"`
}
