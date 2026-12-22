package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// MfaVerifyReq 是登录第二步：第一步返回的票据，加动态码或恢复码。
type MfaVerifyReq struct {
	g.Meta `path:"/member/mfa/verify" method:"post" tags:"会员认证" summary:"会员登录二次验证"`
	Ticket string `json:"ticket" v:"required|max-length:64#member.mfa_ticket_expired|member.mfa_ticket_expired"`
	Code   string `json:"code" v:"required|max-length:16#auth.mfa_code_required|auth.mfa_code_format_invalid"`
}

type MfaVerifyRes = AuthCompleteRes
