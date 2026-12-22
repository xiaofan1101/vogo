// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// CmsCategory is the golang structure of table cms_category for DAO operations like Where/Data.
type CmsCategory struct {
	g.Meta     `orm:"table:cms_category, do:true"`
	Id         any         //
	TenantId   any         //
	Pid        any         //
	Name       any         //
	Slug       any         //
	Type       any         //
	Status     any         //
	Sort       any         //
	Remark     any         //
	CreatedBy  any         //
	UpdatedBy  any         //
	DeletedBy  any         //
	CreatedAt  *gtime.Time //
	UpdatedAt  *gtime.Time //
	DeletedAt  *gtime.Time //
	PathStatus any         // 有效状态：自己和分类链上全部上级都启用时为 1，否则为 2；门户文档中心只认这一列，分类新建、改状态、改上级、从回收站恢复时由 service 整枝重算
}
