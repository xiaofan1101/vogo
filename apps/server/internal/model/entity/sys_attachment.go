// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// SysAttachment is the golang structure for table sys_attachment.
type SysAttachment struct {
	Id              int64       `json:"id"                orm:"id"                description:""`
	TenantId        string      `json:"tenant_id"         orm:"tenant_id"         description:""`
	Name            string      `json:"name"              orm:"name"              description:""`
	Url             string      `json:"url"               orm:"url"               description:""`
	Size            int64       `json:"size"              orm:"size"              description:""`
	Ext             string      `json:"ext"               orm:"ext"               description:""`
	MimeType        string      `json:"mime_type"         orm:"mime_type"         description:""`
	Driver          string      `json:"driver"            orm:"driver"            description:""`
	StorageConfigId int64       `json:"storage_config_id" orm:"storage_config_id" description:"上传时使用的平台存储配置 public.sys_storage_config.id"`
	Path            string      `json:"path"              orm:"path"              description:""`
	Status          int         `json:"status"            orm:"status"            description:""`
	CreatedBy       int64       `json:"created_by"        orm:"created_by"        description:""`
	CreatedAt       *gtime.Time `json:"created_at"        orm:"created_at"        description:""`
	UpdatedBy       int64       `json:"updated_by"        orm:"updated_by"        description:""`
	DeletedBy       int64       `json:"deleted_by"        orm:"deleted_by"        description:""`
	UpdatedAt       *gtime.Time `json:"updated_at"        orm:"updated_at"        description:""`
	DeletedAt       *gtime.Time `json:"deleted_at"        orm:"deleted_at"        description:""`
}
