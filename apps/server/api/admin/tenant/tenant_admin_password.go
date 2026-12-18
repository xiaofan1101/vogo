package tenant

import "github.com/gogf/gf/v2/frame/g"

// TenantAdminListReq 列出平台可以为其重置密码的租户管理员。
type TenantAdminListReq struct {
	g.Meta   `path:"/admins" method:"get" tags:"租户管理" summary:"列出租户管理员" transaction:"service"`
	TenantId string `json:"tenantId" v:"required|max-length:32#common.tenant_id_required|common.tenant_id_too_long"`
}

// TenantAdminItem 是一个可重置密码的租户用户。
type TenantAdminItem struct {
	UserId        int64  `json:"userId,string"`
	Username      string `json:"username"`
	RealName      string `json:"realName"`
	Status        int    `json:"status"`
	IsTenantAdmin bool   `json:"isTenantAdmin"`
}

// TenantAdminListRes 租户管理员列表。fallbackAll 为 true 时租户里没有可识别的租户管理员，列出的是全部启用的本地用户。
type TenantAdminListRes struct {
	Items       []TenantAdminItem `json:"items"`
	FallbackAll bool              `json:"fallbackAll"`
}

// TenantAdminPasswordResetReq 为租户管理员生成临时密码。
type TenantAdminPasswordResetReq struct {
	g.Meta           `path:"/admin-password/reset" method:"post" tags:"租户管理" summary:"重置租户管理员密码" transaction:"service"`
	OperatorPassword string `json:"operatorPassword" v:"max-length:128#auth.password_input_too_long"`
	TenantId         string `json:"tenantId" v:"required|max-length:32#common.tenant_id_required|common.tenant_id_too_long"`
	UserId           int64  `json:"userId,string" v:"required|min:1#tenant.user_required|tenant.user_required"`
	// ClearIpAllowlist 同时清空租户的后台登录 IP 白名单：租户名单设错、管理员换了网络进不了后台时用。
	ClearIpAllowlist bool `json:"clearIpAllowlist" dc:"同时清空租户的后台登录 IP 白名单"`
}

// TenantAdminPasswordResetRes 返回只显示一次的临时密码。
type TenantAdminPasswordResetRes struct {
	UserId             int64  `json:"userId,string"`
	Username           string `json:"username"`
	TemporaryPassword  string `json:"temporaryPassword"`
	MfaCleared         bool   `json:"mfaCleared" dc:"账号原来开启了二次验证，已随重置一并清除；需提醒本人登录后重新开启"`
	IpAllowlistCleared bool   `json:"ipAllowlistCleared" dc:"租户原来设了后台登录 IP 白名单，已按请求清空"`
}
