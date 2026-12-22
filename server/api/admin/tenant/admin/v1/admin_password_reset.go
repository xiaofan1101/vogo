package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// PasswordResetReq 为租户管理员生成临时密码。
type PasswordResetReq struct {
	g.Meta       `path:"/admin-password/reset" method:"post" tags:"租户管理" summary:"重置租户管理员密码" transaction:"service"`
	OperatorCode string `json:"operatorCode" v:"max-length:6#auth.mfa_code_incorrect" dc:"操作人验证器的 6 位动态码"`
	TenantId     string `json:"tenantId" v:"required|max-length:32#common.tenant_id_required|common.tenant_id_too_long"`
	UserId       int64  `json:"userId,string" v:"required|min:1#tenant.user_required|tenant.user_required"`
	// ClearIpAllowlist 同时清空租户的后台登录 IP 白名单：租户名单设错、管理员换了网络进不了后台时用。
	ClearIpAllowlist bool `json:"clearIpAllowlist" dc:"同时清空租户的后台登录 IP 白名单"`
}

// PasswordResetRes 返回只显示一次的临时密码。
type PasswordResetRes struct {
	UserId             int64  `json:"userId,string"`
	Username           string `json:"username"`
	TemporaryPassword  string `json:"temporaryPassword"`
	MfaCleared         bool   `json:"mfaCleared" dc:"账号原来开启了二次验证，已随重置一并清除；需提醒本人登录后重新开启"`
	IpAllowlistCleared bool   `json:"ipAllowlistCleared" dc:"租户原来设了后台登录 IP 白名单，已按请求清空"`
}
