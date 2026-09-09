// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"
)

// AdminIdentitySource is the golang structure for table admin_identity_source.
type AdminIdentitySource struct {
	Id               int64       `json:"id"                 orm:"id"                 description:""`
	TenantId         string      `json:"tenant_id"          orm:"tenant_id"          description:"可信租户上下文，显式查询条件与强制 RLS 同时生效"`
	Name             string      `json:"name"               orm:"name"               description:"显示名称"`
	Kind             string      `json:"kind"               orm:"kind"               description:"身份源类型：目录适配器、仅人事同步 moka/beisen 或仅登录 oauth2/oidc/saml"`
	Status           int         `json:"status"             orm:"status"             description:"业务状态，不等同本地后台账号启停状态"`
	Version          int64       `json:"version"            orm:"version"            description:"乐观配置版本；修改后旧身份验证失效"`
	Settings         *gjson.Json `json:"settings"           orm:"settings"           description:"使用租户、来源 ID 与用途绑定的加密配置；禁止明文存储服务凭证"`
	AutoCreate       bool        `json:"auto_create"        orm:"auto_create"        description:"登录身份源允许准入且匹配角色后建号；人事数据源禁止建号"`
	SyncInterval     int         `json:"sync_interval"      orm:"sync_interval"      description:"全量同步间隔秒数；登录身份源不大于状态有效期一半，人事数据源按配置执行"`
	StaleSeconds     int         `json:"stale_seconds"      orm:"stale_seconds"      description:"目录身份验证结果最大有效秒数"`
	MaxRevokePercent int         `json:"max_revoke_percent" orm:"max_revoke_percent" description:"自动同步允许的撤销比例，超过阈值需人工核对"`
	RootDeptId       int64       `json:"root_dept_id"       orm:"root_dept_id"       description:"来源独立根部门；0 表示尚未同步生成"`
	NextSyncAt       *gtime.Time `json:"next_sync_at"       orm:"next_sync_at"       description:"下一次目录检查时间"`
	LastSyncAt       *gtime.Time `json:"last_sync_at"       orm:"last_sync_at"       description:"最近成功应用完整快照的时间"`
	LastError        string      `json:"last_error"         orm:"last_error"         description:"脱敏后的最近同步错误"`
	CreatedBy        int64       `json:"created_by"         orm:"created_by"         description:"同租户后台创建人；历史审计引用"`
	UpdatedBy        int64       `json:"updated_by"         orm:"updated_by"         description:"同租户后台最后修改人；历史审计引用"`
	CreatedAt        *gtime.Time `json:"created_at"         orm:"created_at"         description:"创建时间"`
	UpdatedAt        *gtime.Time `json:"updated_at"         orm:"updated_at"         description:"更新时间"`
}
