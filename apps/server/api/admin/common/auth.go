package common

import "github.com/gogf/gf/v2/frame/g"

// LoginReq 登录请求
type LoginReq struct {
	g.Meta   `path:"/login" method:"post" tags:"认证" summary:"用户登录"`
	Username string `json:"username" v:"required|max-length:64#auth.username_empty|auth.username_too_long"`
	Password string `json:"password" v:"required|max-length:128#auth.password_empty|auth.password_input_too_long"`
	TenantId string `json:"tenantId" d:"default" v:"max-length:32#auth.tenant_id_too_long"`
	// 同一账号或同一 IP 失败较多后必须提交图形验证码，否则返回 captcha_required。
	CaptchaId     string `json:"captchaId" v:"max-length:64#captcha.id_invalid" dc:"图形验证码 ID（GET /api/v1/captcha 返回）"`
	CaptchaAnswer string `json:"captchaAnswer" v:"max-length:16#captcha.answer_too_long" dc:"图形验证码答案，不区分大小写"`
}

// LoginRes 登录响应。mfaRequired 为 true 时没有令牌，凭 mfaTicket 调用 /mfa/verify 完成二次验证。
type LoginRes struct {
	UserId             int64    `json:"userId,string"`
	TenantId           string   `json:"tenantId"`
	Username           string   `json:"username"`
	RealName           string   `json:"realName"`
	Avatar             string   `json:"avatar"`
	Roles              []string `json:"roles"`
	AccessToken        string   `json:"accessToken"`
	MustChangePassword bool     `json:"mustChangePassword"`
	PasswordExpired    bool     `json:"passwordExpired" dc:"本地密码超过有效天数，登录后只能先修改密码"`
	MfaRequired        bool     `json:"mfaRequired" dc:"密码正确但账号开启了二次验证，需要再提交动态码或恢复码"`
	MfaTicket          string   `json:"mfaTicket,omitempty" dc:"二次验证票据，5 分钟内有效，最多尝试 5 次"`
	MfaSetupRequired   bool     `json:"mfaSetupRequired" dc:"租户要求开启二次验证而账号尚未绑定，登录后只能先去绑定"`
	SessionId          string   `json:"-"`
}

// LoginMfaReq 登录第二步：提交第一步返回的票据和 6 位动态码或一个恢复码。
type LoginMfaReq struct {
	g.Meta `path:"/mfa/verify" method:"post" tags:"认证" summary:"登录二次验证"`
	Ticket string `json:"ticket" v:"required|max-length:64#auth.mfa_ticket_expired_relogin|auth.mfa_ticket_expired_relogin"`
	Code   string `json:"code" v:"required|max-length:16#auth.mfa_code_required|auth.mfa_code_format_invalid"`
}

// LogoutReq 退出登录请求
type LogoutReq struct {
	g.Meta `path:"/logout" method:"post" tags:"认证" summary:"退出登录" transaction:"service"`
}

// LogoutRes 退出登录响应
type LogoutRes struct{}

// UnlockScreenReq 锁屏解锁请求：由服务端核对当前账号的登录密码。
type UnlockScreenReq struct {
	g.Meta   `path:"/unlock" method:"post" tags:"认证" summary:"锁屏解锁" transaction:"service"`
	Password string `json:"password" v:"required|max-length:128#auth.login_password_required|auth.password_input_too_long"`
}

// UnlockScreenRes 锁屏解锁响应
type UnlockScreenRes struct{}

// GetAccessCodesReq 获取权限码请求
type GetAccessCodesReq struct {
	g.Meta `path:"/codes" method:"get" tags:"认证" summary:"获取权限码"`
}

// GetAccessCodesRes 获取权限码响应 - 直接返回 []string 数组
type GetAccessCodesRes []string
