// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// SysDictData is the golang structure for table sys_dict_data.
type SysDictData struct {
	Id             int64       `json:"id"               orm:"id"               description:""`
	TenantId       string      `json:"tenant_id"        orm:"tenant_id"        description:""`
	DictType       string      `json:"dict_type"        orm:"dict_type"        description:""`
	Label          string      `json:"label"            orm:"label"            description:""`
	Value          string      `json:"value"            orm:"value"            description:""`
	CssClass       string      `json:"css_class"        orm:"css_class"        description:""`
	ListClass      string      `json:"list_class"       orm:"list_class"       description:""`
	IsDefault      bool        `json:"is_default"       orm:"is_default"       description:""`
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
