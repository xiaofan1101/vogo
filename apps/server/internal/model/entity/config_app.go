// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// ConfigApp is the golang structure for table config_app.
type ConfigApp struct {
	Id          int64       `json:"id"          orm:"id"          description:""`
	TenantId    string      `json:"tenant_id"   orm:"tenant_id"   description:""`
	AppId       string      `json:"app_id"      orm:"app_id"      description:""`
	Name        string      `json:"name"        orm:"name"        description:""`
	Owner       string      `json:"owner"       orm:"owner"       description:""`
	Description string      `json:"description" orm:"description" description:""`
	Status      int         `json:"status"      orm:"status"      description:""`
	CreatedBy   int64       `json:"created_by"  orm:"created_by"  description:""`
	UpdatedBy   int64       `json:"updated_by"  orm:"updated_by"  description:""`
	DeletedBy   int64       `json:"deleted_by"  orm:"deleted_by"  description:""`
	CreatedAt   *gtime.Time `json:"created_at"  orm:"created_at"  description:""`
	UpdatedAt   *gtime.Time `json:"updated_at"  orm:"updated_at"  description:""`
	DeletedAt   *gtime.Time `json:"deleted_at"  orm:"deleted_at"  description:""`
}
