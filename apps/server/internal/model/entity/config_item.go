// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// ConfigItem is the golang structure for table config_item.
type ConfigItem struct {
	Id          int64       `json:"id"           orm:"id"           description:""`
	TenantId    string      `json:"tenant_id"    orm:"tenant_id"    description:""`
	NamespaceId int64       `json:"namespace_id" orm:"namespace_id" description:""`
	Key         string      `json:"key"          orm:"key"          description:""`
	Value       string      `json:"value"        orm:"value"        description:""`
	ValueType   string      `json:"value_type"   orm:"value_type"   description:""`
	IsSecret    bool        `json:"is_secret"    orm:"is_secret"    description:"配置值是否加密存储并在管理端遮蔽"`
	Status      int         `json:"status"       orm:"status"       description:""`
	Sort        int         `json:"sort"         orm:"sort"         description:""`
	Remark      string      `json:"remark"       orm:"remark"       description:""`
	CreatedBy   int64       `json:"created_by"   orm:"created_by"   description:""`
	UpdatedBy   int64       `json:"updated_by"   orm:"updated_by"   description:""`
	DeletedBy   int64       `json:"deleted_by"   orm:"deleted_by"   description:""`
	CreatedAt   *gtime.Time `json:"created_at"   orm:"created_at"   description:""`
	UpdatedAt   *gtime.Time `json:"updated_at"   orm:"updated_at"   description:""`
	DeletedAt   *gtime.Time `json:"deleted_at"   orm:"deleted_at"   description:""`
}
