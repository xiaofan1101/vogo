package model

// PasswordResetOptionsOutput 是租户可用的找回密码方式，只反映投递通道是否配置好，不含账号信息。
type PasswordResetOptionsOutput struct {
	Email bool
	SMS   bool
}

// PasswordResetSendOutput 是发送找回密码验证码的统一结果：无论账号是否存在、是否绑定该方式都相同。
type PasswordResetSendOutput struct {
	Message string
	// RetryAfterSeconds 是再次发送前要等待的秒数。
	RetryAfterSeconds int
}

// AdminPasswordResetSendInput 是后台用户找回密码第一步：按用户名和找回方式发送验证码。
type AdminPasswordResetSendInput struct {
	TenantID      string
	Username      string
	Channel       string
	CaptchaID     string
	CaptchaAnswer string
}

// AdminPasswordResetInput 是后台用户找回密码第二步：提交验证码和新密码。
type AdminPasswordResetInput struct {
	TenantID    string
	Username    string
	Code        string
	Invitation  bool
	NewPassword string
}

// MemberPasswordResetSendInput 是会员找回密码第一步：短信按手机号、邮件按会员用户名发送验证码。
type MemberPasswordResetSendInput struct {
	TenantID      string
	Host          string
	Channel       string
	Phone         string
	Username      string
	CaptchaID     string
	CaptchaAnswer string
}

// MemberPasswordResetInput 是会员找回密码第二步：提交第一步用的账号标识、验证码和新密码。
type MemberPasswordResetInput struct {
	TenantID    string
	Host        string
	Channel     string
	Phone       string
	Username    string
	Code        string
	Invitation  bool
	NewPassword string
}

// TenantAdminCandidate 是平台重置租户管理员密码时可选的租户用户。
type TenantAdminCandidate struct {
	UserID   int64
	Username string
	RealName string
	Status   int
	// IsTenantAdmin 表示该用户持有租户内置的「租户管理员」角色。
	IsTenantAdmin bool
}

// TenantAdminCandidatesOutput 列出可重置密码的用户。FallbackAll 为 true 表示租户里没有可识别的租户管理员，
// 列出的是该租户全部启用且可本地登录的用户，由操作人自行选择。
type TenantAdminCandidatesOutput struct {
	Items       []TenantAdminCandidate
	FallbackAll bool
}

// TenantAdminPasswordResetOutput 是平台重置租户管理员密码的结果。TemporaryPassword 只在本次响应里返回一次。
type TenantAdminPasswordResetOutput struct {
	UserID            int64
	Username          string
	TemporaryPassword string
	// MfaCleared 表示账号原来开启了二次验证，已随重置一并清除。
	MfaCleared bool
	// IPAllowlistCleared 表示租户原来设了后台登录 IP 白名单，已按请求清空。
	IPAllowlistCleared bool
}
