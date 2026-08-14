// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// ConfigEnvironment is the golang structure for table config_environment.
type ConfigEnvironment struct {
	Id              int64       `json:"id"               orm:"id"               description:""`
	TenantId        string      `json:"tenant_id"        orm:"tenant_id"        description:""`
	AppId           int64       `json:"app_id"           orm:"app_id"           description:""`
	Code            string      `json:"code"             orm:"code"             description:""`
	Name            string      `json:"name"             orm:"name"             description:""`
	RequireApproval bool        `json:"require_approval" orm:"require_approval" description:"发布是否必须由另一名管理员审批"`
	Status          int         `json:"status"           orm:"status"           description:""`
	Sort            int         `json:"sort"             orm:"sort"             description:""`
	CreatedBy       int64       `json:"created_by"       orm:"created_by"       description:""`
	UpdatedBy       int64       `json:"updated_by"       orm:"updated_by"       description:""`
	DeletedBy       int64       `json:"deleted_by"       orm:"deleted_by"       description:""`
	CreatedAt       *gtime.Time `json:"created_at"       orm:"created_at"       description:""`
	UpdatedAt       *gtime.Time `json:"updated_at"       orm:"updated_at"       description:""`
	DeletedAt       *gtime.Time `json:"deleted_at"       orm:"deleted_at"       description:""`
}
