// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// CmsCategory is the golang structure for table cms_category.
type CmsCategory struct {
	Id         int64       `json:"id"          orm:"id"          description:""`
	TenantId   string      `json:"tenant_id"   orm:"tenant_id"   description:""`
	Pid        int64       `json:"pid"         orm:"pid"         description:""`
	Name       string      `json:"name"        orm:"name"        description:""`
	Slug       string      `json:"slug"        orm:"slug"        description:""`
	Type       string      `json:"type"        orm:"type"        description:""`
	Status     int         `json:"status"      orm:"status"      description:""`
	Sort       int         `json:"sort"        orm:"sort"        description:""`
	Remark     string      `json:"remark"      orm:"remark"      description:""`
	CreatedBy  int64       `json:"created_by"  orm:"created_by"  description:""`
	UpdatedBy  int64       `json:"updated_by"  orm:"updated_by"  description:""`
	DeletedBy  int64       `json:"deleted_by"  orm:"deleted_by"  description:""`
	CreatedAt  *gtime.Time `json:"created_at"  orm:"created_at"  description:""`
	UpdatedAt  *gtime.Time `json:"updated_at"  orm:"updated_at"  description:""`
	DeletedAt  *gtime.Time `json:"deleted_at"  orm:"deleted_at"  description:""`
	PathStatus int         `json:"path_status" orm:"path_status" description:"有效状态：自己和分类链上全部上级都启用时为 1，否则为 2；门户文档中心只认这一列，分类新建、改状态、改上级、从回收站恢复时由 service 整枝重算"`
}
