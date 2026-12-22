// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantPackage is the golang structure of table tenant_package for DAO operations like Where/Data.
type TenantPackage struct {
	g.Meta            `orm:"table:tenant_package, do:true"`
	Id                any         //
	Name              any         //
	Code              any         //
	MaxUsers          any         // 最大用户数，0=不限
	MaxStorage        any         // 最大存储空间(MB)，0=不限
	MenuIds           *gjson.Json // 可用菜单ID列表
	Status            any         //
	Sort              any         //
	Remark            any         //
	CreatedBy         any         //
	UpdatedBy         any         //
	DeletedBy         any         //
	CreatedAt         *gtime.Time //
	UpdatedAt         *gtime.Time //
	DeletedAt         *gtime.Time //
	Version           any         // 套餐版本号，菜单或配额变更时递增
	MonthlyPriceCents any         // 套餐单月价格，单位分，0=免费或线下定价
	AllowCustomBrand  any         // 是否允许租户自定义品牌（系统名称、Logo、主色等），关闭时使用平台品牌
}
