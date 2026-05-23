// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantSchemaVersion is the golang structure for table tenant_schema_version.
type TenantSchemaVersion struct {
	TenantId   string      `json:"tenant_id"   orm:"tenant_id"   description:"租户ID"`
	SchemaName string      `json:"schema_name" orm:"schema_name" description:"租户 schema 名称"`
	Version    string      `json:"version"     orm:"version"     description:"已应用的最新租户 schema 迁移版本"`
	Status     string      `json:"status"      orm:"status"      description:"迁移状态: success/failed"`
	Error      string      `json:"error"       orm:"error"       description:"最近一次迁移失败原因"`
	AppliedAt  *gtime.Time `json:"applied_at"  orm:"applied_at"  description:""`
	CreatedAt  *gtime.Time `json:"created_at"  orm:"created_at"  description:""`
	UpdatedAt  *gtime.Time `json:"updated_at"  orm:"updated_at"  description:""`
}
