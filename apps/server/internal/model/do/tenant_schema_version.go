// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantSchemaVersion is the golang structure of table tenant_schema_version for DAO operations like Where/Data.
type TenantSchemaVersion struct {
	g.Meta     `orm:"table:tenant_schema_version, do:true"`
	TenantId   any         // 租户ID
	SchemaName any         // 租户 schema 名称
	Version    any         // 已应用的最新租户 schema 迁移版本
	Status     any         // 迁移状态: success/failed
	Error      any         // 最近一次迁移失败原因
	AppliedAt  *gtime.Time //
	CreatedAt  *gtime.Time //
	UpdatedAt  *gtime.Time //
}
