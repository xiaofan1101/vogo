// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// ConfigAccessKey is the golang structure of table config_access_key for DAO operations like Where/Data.
type ConfigAccessKey struct {
	g.Meta          `orm:"table:config_access_key, do:true"`
	Id              any         //
	TenantId        any         //
	AppId           any         //
	EnvironmentId   any         //
	KeyId           any         //
	Name            any         //
	SecretHash      any         //
	NamespaceScopes *gjson.Json //
	ApiRoleId       any         // 同租户权限引用；角色失效或失联拒绝调用；0 仅用于迁移前旧凭证兼容
	Status          any         //
	ExpiresAt       *gtime.Time //
	LastUsedAt      *gtime.Time //
	CreatedBy       any         //
	UpdatedBy       any         //
	DeletedBy       any         //
	CreatedAt       *gtime.Time //
	UpdatedAt       *gtime.Time //
	DeletedAt       *gtime.Time //
}
