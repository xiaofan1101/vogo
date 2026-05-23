// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// CmsPage is the golang structure for table cms_page.
type CmsPage struct {
	Id             int64       `json:"id"              orm:"id"              description:""`
	TenantId       string      `json:"tenant_id"       orm:"tenant_id"       description:""`
	Title          string      `json:"title"           orm:"title"           description:""`
	Slug           string      `json:"slug"            orm:"slug"            description:""`
	Status         int         `json:"status"          orm:"status"          description:""`
	Sort           int         `json:"sort"            orm:"sort"            description:""`
	Remark         string      `json:"remark"          orm:"remark"          description:""`
	SeoTitle       string      `json:"seo_title"       orm:"seo_title"       description:""`
	SeoKeywords    string      `json:"seo_keywords"    orm:"seo_keywords"    description:""`
	SeoDescription string      `json:"seo_description" orm:"seo_description" description:""`
	CreatedBy      int64       `json:"created_by"      orm:"created_by"      description:""`
	UpdatedBy      int64       `json:"updated_by"      orm:"updated_by"      description:""`
	DeletedBy      int64       `json:"deleted_by"      orm:"deleted_by"      description:""`
	CreatedAt      *gtime.Time `json:"created_at"      orm:"created_at"      description:""`
	UpdatedAt      *gtime.Time `json:"updated_at"      orm:"updated_at"      description:""`
	DeletedAt      *gtime.Time `json:"deleted_at"      orm:"deleted_at"      description:""`
}
