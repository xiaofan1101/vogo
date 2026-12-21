package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// MfaEnableReq 用一次动态码确认绑定并开启二次验证。
type MfaEnableReq struct {
	g.Meta `path:"/member/mfa/enable" method:"post" tags:"会员认证" summary:"确认开启二次验证" auth:"memberSession"`
	Code   string `json:"code" v:"required|max-length:16#member.mfa_authenticator_code_required|member.mfa_code_format_invalid"`
}

type MfaEnableRes = MfaRecoveryCodesRes
