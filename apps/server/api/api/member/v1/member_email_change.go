package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// EmailChangeReq 更换邮箱第二步：验证码正确时保存新邮箱并记为已验证，同时消费许可。
type EmailChangeReq struct {
	g.Meta `path:"/member/email/change" method:"post" tags:"会员认证" summary:"验证新邮箱并更换" auth:"memberSession"`
	Grant  string `json:"grant" v:"required|length:43,43#member_auth.reauthentication_required|member_auth.reauthentication_required" dc:"更换邮箱（change_email）的再验证许可"`
	Email  string `json:"email" v:"required|email|max-length:160#member.email_required|common.email_invalid|common.email_too_long"`
	Code   string `json:"code" v:"required|length:6,6#auth.reset_code_required|auth.reset_code_format"`
}

type EmailChangeRes = AuthEmptyRes
