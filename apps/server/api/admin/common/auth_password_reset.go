package common

import "github.com/gogf/gf/v2/frame/g"

// PasswordResetOptionsReq 查询租户可用的找回密码方式。只反映邮件、短信通道是否配置好，不涉及任何账号。
type PasswordResetOptionsReq struct {
	g.Meta   `path:"/forgot-password/options" method:"get" tags:"认证" summary:"找回密码可用方式"`
	TenantId string `json:"tenantId" d:"default" v:"max-length:32#auth.tenant_id_too_long"`
}

// PasswordResetOptionsRes 找回密码可用方式。
type PasswordResetOptionsRes struct {
	Email bool `json:"email"`
	Sms   bool `json:"sms"`
}

// PasswordResetSendCodeReq 找回密码第一步：按用户名和找回方式发送验证码。
type PasswordResetSendCodeReq struct {
	g.Meta   `path:"/forgot-password/send-code" method:"post" tags:"认证" summary:"发送找回密码验证码"`
	TenantId string `json:"tenantId" d:"default" v:"max-length:32#auth.tenant_id_too_long"`
	Username string `json:"username" v:"required|max-length:64#auth.username_required|auth.username_too_long"`
	Channel  string `json:"channel" v:"required|in:email,sms#auth.reset_channel_required|auth.reset_channel_invalid"`
	// 发送验证码总是要求图形验证码：没有提交返回 captcha_required，错误或失效返回 captcha_invalid。
	CaptchaId     string `json:"captchaId" v:"max-length:64#captcha.id_invalid" dc:"图形验证码 ID（GET /api/v1/captcha 返回）"`
	CaptchaAnswer string `json:"captchaAnswer" v:"max-length:16#captcha.answer_too_long" dc:"图形验证码答案，不区分大小写"`
}

// PasswordResetSendCodeRes 统一的发送结果：无论账号是否存在、是否绑定该方式都相同。
type PasswordResetSendCodeRes struct {
	Message           string `json:"message"`
	RetryAfterSeconds int    `json:"retryAfterSeconds"`
}

// PasswordResetReq 找回密码第二步：提交验证码和新密码。
type PasswordResetReq struct {
	g.Meta      `path:"/forgot-password/reset" method:"post" tags:"认证" summary:"用验证码重置密码"`
	TenantId    string `json:"tenantId" d:"default" v:"max-length:32#auth.tenant_id_too_long"`
	Username    string `json:"username" v:"required|max-length:64#auth.username_required|auth.username_too_long"`
	Code        string `json:"code" v:"required|length:6,6#auth.reset_code_required|auth.reset_code_format"`
	Invitation  bool   `json:"invitation" dc:"使用邮件邀请激活未登录过的本地账号"`
	NewPassword string `json:"newPassword" v:"required|max-length:128#auth.new_password_required|auth.password_input_too_long"`
}

// PasswordResetRes 重置成功。
type PasswordResetRes struct{}
