package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// GetListReq 租户列表请求
type GetListReq struct {
	g.Meta        `path:"/list" method:"get" tags:"租户管理" summary:"获取租户列表"`
	SortBy        string `json:"sortBy" v:"max-length:64#list_filter.order_invalid"`
	SortDirection string `json:"sortDirection" v:"max-length:4#list_filter.order_invalid"`
	Page          int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize      int    `json:"pageSize" d:"10" v:"min:1|max:1000#common.page_size_too_small|common.page_size_max_1000"`
	Name          string `json:"name" v:"max-length:100#tenant.name_too_long"`
	Id            string `json:"id" v:"max-length:32#common.tenant_id_too_long"`
	PackageId     string `json:"packageId" v:"max-length:32#tenant.package_id_too_long"`
	Status        int    `json:"status"`
	ContactName   string `json:"contactName" v:"max-length:50#tenant.contact_name_too_long"`
}

// GetListRes 租户列表响应
type GetListRes struct {
	Items []Item `json:"items"`
	Total int    `json:"total"`
	// PlatformMaintenance 为 true 时平台整体维护中：平台租户以外的全部租户只能看、不能改；后两项是进入维护的时间和设维护的人。
	PlatformMaintenance              bool   `json:"platformMaintenance"`
	PlatformMaintenanceStartedAt     string `json:"platformMaintenanceStartedAt"`
	PlatformMaintenanceStartedByName string `json:"platformMaintenanceStartedByName"`
}
