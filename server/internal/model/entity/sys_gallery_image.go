// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// SysGalleryImage is the golang structure for table sys_gallery_image.
type SysGalleryImage struct {
	Id           int64       `json:"id"            orm:"id"            description:"主键"`
	TenantId     string      `json:"tenant_id"     orm:"tenant_id"     description:"租户标识，default 为平台内置图片"`
	Name         string      `json:"name"          orm:"name"          description:"图片名称"`
	AttachmentId int64       `json:"attachment_id" orm:"attachment_id" description:"同租户附件 ID"`
	Status       int         `json:"status"        orm:"status"        description:"状态：1 启用，2 停用"`
	Sort         int         `json:"sort"          orm:"sort"          description:"排序，越小越靠前"`
	CreatedBy    int64       `json:"created_by"    orm:"created_by"    description:"创建人"`
	UpdatedBy    int64       `json:"updated_by"    orm:"updated_by"    description:"最后操作人"`
	CreatedAt    *gtime.Time `json:"created_at"    orm:"created_at"    description:"创建时间"`
	UpdatedAt    *gtime.Time `json:"updated_at"    orm:"updated_at"    description:"更新时间"`
}
