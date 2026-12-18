package v1

import "github.com/gogf/gf/v2/frame/g"

// PasswordForgotOptionsReq 查询会员可用的找回密码方式，只反映短信、邮件通道是否配置好。
type PasswordForgotOptionsReq struct {
	g.Meta   `path:"/member/password/forgot/options" method:"get" tags:"会员认证" summary:"会员找回密码可用方式"`
	TenantId string `json:"tenantId" v:"max-length:32#common.tenant_id_too_long"`
}

type PasswordForgotOptionsRes struct {
	Sms   bool `json:"sms"`
	Email bool `json:"email"`
}

// PasswordForgotSendReq 会员找回密码第一步：短信按手机号发送，邮件按会员账号发送到绑定邮箱。
type PasswordForgotSendReq struct {
	g.Meta   `path:"/member/password/forgot/send" method:"post" tags:"会员认证" summary:"发送会员找回密码验证码"`
	TenantId string `json:"tenantId" v:"max-length:32#common.tenant_id_too_long"`
	Channel  string `json:"channel" v:"required|in:sms,email#auth.reset_channel_required|auth.reset_channel_invalid"`
	Phone    string `json:"phone" v:"required-if:channel,sms|max-length:32#member.phone_required|member.phone_too_long"`
	Username string `json:"username" v:"required-if:channel,email|max-length:100#member.reset_account_required|member.account_too_long"`
	// 发送验证码总是要求图形验证码：没有提交返回 captcha_required，错误或失效返回 captcha_invalid。
	CaptchaId     string `json:"captchaId" v:"max-length:64#captcha.id_invalid" dc:"图形验证码 ID（GET /api/v1/captcha 返回）"`
	CaptchaAnswer string `json:"captchaAnswer" v:"max-length:16#captcha.answer_too_long" dc:"图形验证码答案，不区分大小写"`
}

// PasswordForgotSendRes 统一的发送结果：无论账号是否存在、是否绑定该方式都相同。
type PasswordForgotSendRes struct {
	Message           string `json:"message"`
	RetryAfterSeconds int    `json:"retryAfterSeconds"`
}

// PasswordForgotResetReq 会员找回密码第二步：提交第一步用的手机号或账号、验证码和新密码。
type PasswordForgotResetReq struct {
	g.Meta      `path:"/member/password/forgot/reset" method:"post" tags:"会员认证" summary:"会员用验证码重置密码"`
	TenantId    string `json:"tenantId" v:"max-length:32#common.tenant_id_too_long"`
	Channel     string `json:"channel" v:"required|in:sms,email#auth.reset_channel_required|auth.reset_channel_invalid"`
	Phone       string `json:"phone" v:"required-if:channel,sms|max-length:32#member.phone_required|member.phone_too_long"`
	Username    string `json:"username" v:"required-if:channel,email|max-length:100#member.reset_account_required|member.account_too_long"`
	Code        string `json:"code" v:"required|length:6,6#auth.reset_code_required|auth.reset_code_format"`
	Invitation  bool   `json:"invitation" dc:"使用邮件邀请激活未登录过的本地账号"`
	NewPassword string `json:"newPassword" v:"required|max-length:128#auth.new_password_required|member.new_password_too_long"`
}

type PasswordForgotResetRes struct{}
