// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// CmsPage is the golang structure of table cms_page for DAO operations like Where/Data.
type CmsPage struct {
	g.Meta         `orm:"table:cms_page, do:true"`
	Id             any         //
	TenantId       any         //
	Title          any         //
	Slug           any         //
	Status         any         //
	Sort           any         //
	Remark         any         //
	SeoTitle       any         //
	SeoKeywords    any         //
	SeoDescription any         //
	CreatedBy      any         //
	UpdatedBy      any         //
	DeletedBy      any         //
	CreatedAt      *gtime.Time //
	UpdatedAt      *gtime.Time //
	DeletedAt      *gtime.Time //
}
