package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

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
