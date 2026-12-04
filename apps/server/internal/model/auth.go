package model

import "github.com/gogf/gf/v2/os/gtime"

type LoginInput struct {
	// ExternalIdentityID is set only after server-side enterprise authentication.
	ExternalIdentityID int64 `json:"-"`
	Username           string
	Password           string
	TenantID           string
	// CaptchaID、CaptchaAnswer 是图形验证码；失败次数较多时本地密码登录必须提交。
	CaptchaID     string
	CaptchaAnswer string
}

type LoginOutput struct {
	UserID             int64
	TenantID           string
	Username           string
	RealName           string
	Avatar             string
	Roles              []string
	AccessToken        string
	SessionMaxAge      int // 访问令牌与服务端在线会话共用的有效秒数
	SingleSessionOnly  bool
	MustChangePassword bool
	// PasswordExpired 表示本地密码超过了有效天数；此时 MustChangePassword 也为 true，登录后只能先修改密码。
	PasswordExpired bool
	// MfaRequired 表示密码正确但账号开启了二次验证：此时不签发令牌，只返回 MfaTicket，凭它和验证码完成第二步。
	MfaRequired bool
	MfaTicket   string
	// MfaSetupRequired 表示租户要求后台账号开启二次验证而该账号还没有绑定，登录后只能先去绑定。
	MfaSetupRequired bool
	SessionID        string
	SessionVersion   int64
}

// LoginMfaInput 是登录第二步：第一步返回的票据，加上 6 位动态码或一个恢复码。
type LoginMfaInput struct {
	Ticket string
	Code   string
}

// AccountMfaStatus 是当前账号的二次验证状态。
type AccountMfaStatus struct {
	Enabled bool
	// Available 为 false 表示账号由企业身份源登录，不使用本系统的二次验证。
	Available              bool
	Required               bool
	EnabledAt              *gtime.Time
	RecoveryCodesRemaining int
}

// AccountMfaSetup 是开始绑定时返回的密钥：确认一次动态码后才真正开启。
type AccountMfaSetup struct {
	OtpauthURI string
	Secret     string
	Issuer     string
	Account    string
}

// AccountMfaDisableInput 关闭二次验证需要当前密码，加上动态码或恢复码。
type AccountMfaDisableInput struct {
	Password string
	Code     string
}
