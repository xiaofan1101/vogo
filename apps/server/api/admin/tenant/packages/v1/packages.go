package v1

import (
	tenantapi "vogo/api/admin/tenant"
)

// Item 套餐列表项
type Item struct {
	tenantapi.AuditInfo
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

type Fields struct {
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
