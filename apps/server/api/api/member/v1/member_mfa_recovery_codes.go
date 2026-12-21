package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// MfaRecoveryCodesRes 返回新的恢复码，只显示这一次。
type MfaRecoveryCodesRes struct {
	RecoveryCodes []string `json:"recoveryCodes" dc:"恢复码明文，只显示这一次"`
}

// MfaRecoveryCodesReq 用动态码确认后重新生成恢复码，旧的全部作废。
type MfaRecoveryCodesReq struct {
	g.Meta `path:"/member/mfa/recovery-codes" method:"post" tags:"会员认证" summary:"重新生成二次验证恢复码" auth:"memberSession"`
	Code   string `json:"code" v:"required|max-length:16#member.mfa_authenticator_code_required|member.mfa_code_format_invalid"`
}
