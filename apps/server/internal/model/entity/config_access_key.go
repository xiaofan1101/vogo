// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"
)

// ConfigAccessKey is the golang structure for table config_access_key.
type ConfigAccessKey struct {
	Id              int64       `json:"id"               orm:"id"               description:""`
	TenantId        string      `json:"tenant_id"        orm:"tenant_id"        description:""`
	AppId           int64       `json:"app_id"           orm:"app_id"           description:""`
	EnvironmentId   int64       `json:"environment_id"   orm:"environment_id"   description:""`
	KeyId           string      `json:"key_id"           orm:"key_id"           description:""`
	Name            string      `json:"name"             orm:"name"             description:""`
	SecretHash      string      `json:"secret_hash"      orm:"secret_hash"      description:""`
	NamespaceScopes *gjson.Json `json:"namespace_scopes" orm:"namespace_scopes" description:""`
	ApiRoleId       int64       `json:"api_role_id"      orm:"api_role_id"      description:"同租户权限引用；角色失效或失联拒绝调用；0 仅用于迁移前旧凭证兼容"`
	Status          int         `json:"status"           orm:"status"           description:""`
	ExpiresAt       *gtime.Time `json:"expires_at"       orm:"expires_at"       description:""`
	LastUsedAt      *gtime.Time `json:"last_used_at"     orm:"last_used_at"     description:""`
	CreatedBy       int64       `json:"created_by"       orm:"created_by"       description:""`
	UpdatedBy       int64       `json:"updated_by"       orm:"updated_by"       description:""`
	DeletedBy       int64       `json:"deleted_by"       orm:"deleted_by"       description:""`
	CreatedAt       *gtime.Time `json:"created_at"       orm:"created_at"       description:""`
	UpdatedAt       *gtime.Time `json:"updated_at"       orm:"updated_at"       description:""`
	DeletedAt       *gtime.Time `json:"deleted_at"       orm:"deleted_at"       description:""`
}
