// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// AuthSessionVersion is the golang structure for table auth_session_version.
type AuthSessionVersion struct {
	TenantId      string      `json:"tenant_id"      orm:"tenant_id"      description:""`
	PrincipalType string      `json:"principal_type" orm:"principal_type" description:"主体类型：admin 后台用户，member 前台会员"`
	PrincipalId   int64       `json:"principal_id"   orm:"principal_id"   description:""`
	Version       int64       `json:"version"        orm:"version"        description:"单调递增会话版本，JWT 必须与数据库当前值一致"`
	UpdatedAt     *gtime.Time `json:"updated_at"     orm:"updated_at"     description:""`
}
