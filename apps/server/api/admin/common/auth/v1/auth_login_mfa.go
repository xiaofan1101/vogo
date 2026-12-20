package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// LoginMfaReq 登录第二步：提交第一步返回的票据和 6 位动态码或一个恢复码。
type LoginMfaReq struct {
	g.Meta `path:"/mfa/verify" method:"post" tags:"认证" summary:"登录二次验证"`
	Ticket string `json:"ticket" v:"required|max-length:64#auth.mfa_ticket_expired_relogin|auth.mfa_ticket_expired_relogin"`
	Code   string `json:"code" v:"required|max-length:16#auth.mfa_code_required|auth.mfa_code_format_invalid"`
}

type LoginMfaRes = LoginRes
