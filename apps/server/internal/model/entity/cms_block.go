// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"
)

// CmsBlock is the golang structure for table cms_block.
type CmsBlock struct {
	Id             int64       `json:"id"               orm:"id"               description:""`
	TenantId       string      `json:"tenant_id"        orm:"tenant_id"        description:""`
	PageSlug       string      `json:"page_slug"        orm:"page_slug"        description:""`
	Code           string      `json:"code"             orm:"code"             description:""`
	Title          string      `json:"title"            orm:"title"            description:""`
	Subtitle       string      `json:"subtitle"         orm:"subtitle"         description:""`
	Content        string      `json:"content"          orm:"content"          description:""`
	Image          string      `json:"image"            orm:"image"            description:""`
	LinkUrl        string      `json:"link_url"         orm:"link_url"         description:""`
	Extra          *gjson.Json `json:"extra"            orm:"extra"            description:""`
	Status         int         `json:"status"           orm:"status"           description:""`
	Sort           int         `json:"sort"             orm:"sort"             description:""`
	Remark         string      `json:"remark"           orm:"remark"           description:""`
	CreatedBy      int64       `json:"created_by"       orm:"created_by"       description:""`
	UpdatedBy      int64       `json:"updated_by"       orm:"updated_by"       description:""`
	DeletedBy      int64       `json:"deleted_by"       orm:"deleted_by"       description:""`
	CreatedAt      *gtime.Time `json:"created_at"       orm:"created_at"       description:""`
	UpdatedAt      *gtime.Time `json:"updated_at"       orm:"updated_at"       description:""`
	DeletedAt      *gtime.Time `json:"deleted_at"       orm:"deleted_at"       description:""`
	DeleteParentId int64       `json:"delete_parent_id" orm:"delete_parent_id" description:"软删除时的原父记录 ID，防止同名父记录重建后关联错位"`
}
