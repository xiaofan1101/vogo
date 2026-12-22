package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// MfaRecoveryCodesReq 用动态码确认后重新生成恢复码，旧恢复码全部作废。
type MfaRecoveryCodesReq struct {
	g.Meta `path:"/mfa/recovery-codes" method:"post" tags:"用户" summary:"重新生成二次验证恢复码" transaction:"service"`
	Code   string `json:"code" v:"required|max-length:16#user.mfa_code_required|user.mfa_code_format_invalid"`
}

// MfaRecoveryCodesRes 新的恢复码，只在这次响应中显示。
type MfaRecoveryCodesRes struct {
	RecoveryCodes []string `json:"recoveryCodes" dc:"10 个恢复码，每个只能用一次，服务端只保存哈希"`
}
