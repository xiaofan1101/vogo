// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantPackage is the golang structure for table tenant_package.
type TenantPackage struct {
	Id                string      `json:"id"                  orm:"id"                  description:""`
	Name              string      `json:"name"                orm:"name"                description:""`
	Code              string      `json:"code"                orm:"code"                description:""`
	MaxUsers          int         `json:"max_users"           orm:"max_users"           description:"最大用户数，0=不限"`
	MaxStorage        int64       `json:"max_storage"         orm:"max_storage"         description:"最大存储空间(MB)，0=不限"`
	MenuIds           *gjson.Json `json:"menu_ids"            orm:"menu_ids"            description:"可用菜单ID列表"`
	Status            int         `json:"status"              orm:"status"              description:""`
	Sort              int         `json:"sort"                orm:"sort"                description:""`
	Remark            string      `json:"remark"              orm:"remark"              description:""`
	CreatedBy         int64       `json:"created_by"          orm:"created_by"          description:""`
	UpdatedBy         int64       `json:"updated_by"          orm:"updated_by"          description:""`
	DeletedBy         int64       `json:"deleted_by"          orm:"deleted_by"          description:""`
	CreatedAt         *gtime.Time `json:"created_at"          orm:"created_at"          description:""`
	UpdatedAt         *gtime.Time `json:"updated_at"          orm:"updated_at"          description:""`
	DeletedAt         *gtime.Time `json:"deleted_at"          orm:"deleted_at"          description:""`
	Version           int         `json:"version"             orm:"version"             description:"套餐版本号，菜单或配额变更时递增"`
	MonthlyPriceCents int64       `json:"monthly_price_cents" orm:"monthly_price_cents" description:"套餐单月价格，单位分，0=免费或线下定价"`
	AllowCustomBrand  bool        `json:"allow_custom_brand"  orm:"allow_custom_brand"  description:"是否允许租户自定义品牌（系统名称、Logo、主色等），关闭时使用平台品牌"`
}
