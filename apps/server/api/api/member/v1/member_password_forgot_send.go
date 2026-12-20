package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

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
