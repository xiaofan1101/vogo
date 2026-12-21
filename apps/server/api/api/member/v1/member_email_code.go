package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// EmailCodeReq 更换邮箱第一步：先用 change_email 再验证拿到许可，再向新邮箱发送验证码。发送只核对许可，不消费。
type EmailCodeReq struct {
	g.Meta `path:"/member/email/code" method:"post" tags:"会员认证" summary:"向新邮箱发送验证码" auth:"memberSession"`
	Grant  string `json:"grant" v:"required|length:43,43#member_auth.reauthentication_required|member_auth.reauthentication_required" dc:"更换邮箱（change_email）的再验证许可"`
	Email  string `json:"email" v:"required|email|max-length:160#member.email_required|common.email_invalid|common.email_too_long"`
}

type EmailCodeRes struct {
	RetryAfter int `json:"retryAfter" dc:"多少秒后可以重新获取"`
	ExpiresIn  int `json:"expiresIn" dc:"验证码多少秒内有效"`
}
