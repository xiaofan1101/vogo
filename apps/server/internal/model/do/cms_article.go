// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// CmsArticle is the golang structure of table cms_article for DAO operations like Where/Data.
type CmsArticle struct {
	g.Meta         `orm:"table:cms_article, do:true"`
	Id             any         //
	TenantId       any         //
	CategoryId     any         //
	Title          any         //
	Slug           any         //
	Summary        any         //
	Content        any         //
	Cover          any         //
	Type           any         //
	Status         any         //
	Sort           any         //
	SeoTitle       any         //
	SeoKeywords    any         //
	SeoDescription any         //
	Remark         any         //
	PublishedAt    *gtime.Time //
	CreatedBy      any         //
	UpdatedBy      any         //
	DeletedBy      any         //
	CreatedAt      *gtime.Time //
	UpdatedAt      *gtime.Time //
	DeletedAt      *gtime.Time //
}
