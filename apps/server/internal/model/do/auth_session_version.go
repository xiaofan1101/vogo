// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// AuthSessionVersion is the golang structure of table auth_session_version for DAO operations like Where/Data.
type AuthSessionVersion struct {
	g.Meta        `orm:"table:auth_session_version, do:true"`
	TenantId      any         //
	PrincipalType any         // 主体类型：admin 后台用户，member 前台会员
	PrincipalId   any         //
	Version       any         // 单调递增会话版本，JWT 必须与数据库当前值一致
	UpdatedAt     *gtime.Time //
}
