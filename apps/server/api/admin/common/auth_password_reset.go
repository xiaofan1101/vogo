package common

import "github.com/gogf/gf/v2/frame/g"

// PasswordResetOptionsReq 查询租户可用的找回密码方式。只反映邮件、短信通道是否配置好，不涉及任何账号。
type PasswordResetOptionsReq struct {
	g.Meta   `path:"/forgot-password/options" method:"get" tags:"认证" summary:"找回密码可用方式"`
	TenantId string `json:"tenantId" d:"default" v:"max-length:32#租户编号不能超过32个字符"`
}

// PasswordResetOptionsRes 找回密码可用方式。
type PasswordResetOptionsRes struct {
	Email bool `json:"email"`
	Sms   bool `json:"sms"`
}

// PasswordResetSendCodeReq 找回密码第一步：按用户名和找回方式发送验证码。
type PasswordResetSendCodeReq struct {
	g.Meta   `path:"/forgot-password/send-code" method:"post" tags:"认证" summary:"发送找回密码验证码"`
	TenantId string `json:"tenantId" d:"default" v:"max-length:32#租户编号不能超过32个字符"`
	Username string `json:"username" v:"required|max-length:64#请输入用户名|用户名不能超过64个字符"`
	Channel  string `json:"channel" v:"required|in:email,sms#请选择找回方式|找回方式无效"`
	// 发送验证码总是要求图形验证码：没有提交返回 captcha_required，错误或失效返回 captcha_invalid。
	CaptchaId     string `json:"captchaId" v:"max-length:64#验证码编号无效" dc:"图形验证码 ID（GET /api/v1/captcha 返回）"`
	CaptchaAnswer string `json:"captchaAnswer" v:"max-length:16#验证码不能超过16个字符" dc:"图形验证码答案，不区分大小写"`
}

// PasswordResetSendCodeRes 统一的发送结果：无论账号是否存在、是否绑定该方式都相同。
type PasswordResetSendCodeRes struct {
	Message           string `json:"message"`
	RetryAfterSeconds int    `json:"retryAfterSeconds"`
}

// PasswordResetReq 找回密码第二步：提交验证码和新密码。
type PasswordResetReq struct {
	g.Meta      `path:"/forgot-password/reset" method:"post" tags:"认证" summary:"用验证码重置密码"`
	TenantId    string `json:"tenantId" d:"default" v:"max-length:32#租户编号不能超过32个字符"`
	Username    string `json:"username" v:"required|max-length:64#请输入用户名|用户名不能超过64个字符"`
	Code        string `json:"code" v:"required|length:6,6#请输入验证码|验证码为6位数字"`
	NewPassword string `json:"newPassword" v:"required|max-length:128#请输入新密码|密码不能超过128个字符"`
}

// PasswordResetRes 重置成功。
type PasswordResetRes struct{}
