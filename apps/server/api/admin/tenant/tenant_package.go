package tenant

import "github.com/gogf/gf/v2/frame/g"

// TenantPackageListReq 套餐列表请求
type TenantPackageListReq struct {
	g.Meta        `path:"/list" method:"get" tags:"套餐管理" summary:"获取套餐列表"`
	SortBy        string `json:"sortBy" v:"max-length:64#list_filter.order_invalid"`
	SortDirection string `json:"sortDirection" v:"max-length:4#list_filter.order_invalid"`
	Page          int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize      int    `json:"pageSize" d:"10" v:"min:1|max:1000#common.page_size_too_small|common.page_size_max_1000"`
	Name          string `json:"name" v:"max-length:100#tenant.package_name_too_long"`
	Code          string `json:"code" v:"max-length:50#tenant.package_code_too_long"`
	Status        int    `json:"status"`
}

// TenantPackageListRes 套餐列表响应
type TenantPackageListRes struct {
	Items []TenantPackageItem `json:"items"`
	Total int                 `json:"total"`
}

// TenantPackageItem 套餐列表项
type TenantPackageItem struct {
	AuditInfo
	Id                string `json:"id"`
	Name              string `json:"name"`
	Code              string `json:"code"`
	MaxUsers          int    `json:"maxUsers"`
	MaxStorage        int64  `json:"maxStorage"`
	MonthlyPriceCents int64  `json:"monthlyPriceCents"`
	AllowCustomBrand  bool   `json:"allowCustomBrand" dc:"是否允许租户自定义品牌"`
	Status            int    `json:"status"`
	Sort              int    `json:"sort"`
	Remark            string `json:"remark"`
	TenantCount       int    `json:"tenantCount"`
}

// TenantPackageDetailReq 套餐详情请求
type TenantPackageDetailReq struct {
	g.Meta `path:"/detail" method:"get" tags:"套餐管理" summary:"获取套餐详情"`
	Id     string `json:"id" v:"required|max-length:32#tenant.package_id_required|tenant.package_id_too_long"`
}

// TenantPackageDetailRes 套餐详情响应
type TenantPackageDetailRes struct {
	Id                string  `json:"id"`
	Name              string  `json:"name"`
	Code              string  `json:"code"`
	Version           int     `json:"version"`
	MaxUsers          int     `json:"maxUsers"`
	MaxStorage        int64   `json:"maxStorage"`
	MonthlyPriceCents int64   `json:"monthlyPriceCents"`
	AllowCustomBrand  bool    `json:"allowCustomBrand" dc:"是否允许租户自定义品牌"`
	MenuIds           []int64 `json:"menuIds"`
	Status            int     `json:"status"`
	Sort              int     `json:"sort"`
	Remark            string  `json:"remark"`
	CreatedAt         string  `json:"createdAt"`
}

// TenantPackageEditReq 套餐编辑请求（创建/更新）
type TenantPackageEditReq struct {
	g.Meta            `path:"/edit" method:"post" tags:"套餐管理" summary:"创建或更新套餐"`
	Id                string  `json:"id" v:"max-length:32#tenant.package_id_too_long"`
	Name              string  `json:"name" v:"required|max-length:100#tenant.package_name_required|tenant.package_name_too_long"`
	Code              string  `json:"code" v:"required|max-length:50#tenant.package_code_required|tenant.package_code_too_long"`
	MaxUsers          int     `json:"maxUsers" d:"0"`
	MaxStorage        int64   `json:"maxStorage" d:"0"`
	MonthlyPriceCents int64   `json:"monthlyPriceCents" d:"0"`
	AllowCustomBrand  bool    `json:"allowCustomBrand" dc:"是否允许租户自定义品牌，关闭时租户使用平台品牌"`
	MenuIds           []int64 `json:"menuIds" v:"max-length:1000#tenant.package_menus_too_many"`
	Status            int     `json:"status" d:"1"`
	Sort              *int    `json:"sort"`
	Remark            string  `json:"remark" v:"max-length:500#common.remark_too_long"`
}

// TenantPackageEditRes 套餐编辑响应
type TenantPackageEditRes struct{}

// TenantPackageDeleteReq 套餐删除请求
type TenantPackageDeleteReq struct {
	g.Meta `path:"/delete" method:"post" tags:"套餐管理" summary:"删除套餐"`
	Ids    []string `json:"ids" v:"required|max-length:100|foreach|length:0,32#tenant.package_delete_selection_required|common.batch_limit||tenant.package_id_too_long"`
}

// TenantPackageDeleteRes 套餐删除响应
type TenantPackageDeleteRes struct{}

// TenantPackageStatusReq 套餐状态修改请求
type TenantPackageStatusReq struct {
	g.Meta `path:"/status" method:"post" tags:"套餐管理" summary:"修改套餐状态"`
	Ids    []string `json:"ids" v:"required|max-length:100|foreach|length:0,32#tenant.package_required|common.batch_limit||tenant.package_id_too_long"`
	Status int      `json:"status" v:"required|in:1,2#common.status_required|common.status_invalid"`
}

// TenantPackageStatusRes 套餐状态修改响应
type TenantPackageStatusRes struct{}

// TenantPackageSyncPreviewReq 套餐同步预览请求
type TenantPackageSyncPreviewReq struct {
	g.Meta `path:"/sync-preview" method:"get" tags:"套餐管理" summary:"预览套餐同步影响"`
	Id     string `json:"id" v:"required|max-length:32#tenant.package_id_required|tenant.package_id_too_long"`
}

// TenantPackageSyncPreviewRes 套餐同步预览响应
type TenantPackageSyncPreviewRes struct {
	PackageId      string  `json:"packageId"`
	PackageVersion int     `json:"packageVersion"`
	TenantCount    int     `json:"tenantCount"`
	MenuCount      int     `json:"menuCount"`
	MenuIds        []int64 `json:"menuIds"`
}

// TenantPackageSyncReq 套餐同步请求
type TenantPackageSyncReq struct {
	g.Meta        `path:"/sync" method:"post" tags:"套餐管理" summary:"同步套餐菜单到关联租户"`
	Id            string `json:"id" v:"required|max-length:32#tenant.package_id_required|tenant.package_id_too_long"`
	RemoveMissing bool   `json:"removeMissing"`
}

// TenantPackageSyncRes 套餐同步响应
type TenantPackageSyncRes struct {
	TenantCount int `json:"tenantCount"`
}
