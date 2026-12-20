package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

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
