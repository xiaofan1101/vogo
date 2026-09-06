// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// CmsBlock is the golang structure of table cms_block for DAO operations like Where/Data.
type CmsBlock struct {
	g.Meta         `orm:"table:cms_block, do:true"`
	Id             any         //
	TenantId       any         //
	PageSlug       any         //
	Code           any         //
	Title          any         //
	Subtitle       any         //
	Content        any         //
	Image          any         //
	LinkUrl        any         //
	Extra          *gjson.Json //
	Status         any         //
	Sort           any         //
	Remark         any         //
	CreatedBy      any         //
	UpdatedBy      any         //
	DeletedBy      any         //
	CreatedAt      *gtime.Time //
	UpdatedAt      *gtime.Time //
	DeletedAt      *gtime.Time //
	DeleteParentId any         // 软删除时的原父记录 ID，防止同名父记录重建后关联错位
}
