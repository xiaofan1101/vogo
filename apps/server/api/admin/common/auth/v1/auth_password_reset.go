package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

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
