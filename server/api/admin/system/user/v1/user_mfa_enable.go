package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// MfaEnableReq 确认动态码并开启二次验证。
type MfaEnableReq struct {
	g.Meta `path:"/mfa/enable" method:"post" tags:"用户" summary:"开启二次验证" transaction:"service"`
	Code   string `json:"code" v:"required|max-length:16#user.mfa_code_required|user.mfa_code_format_invalid"`
}

// MfaEnableRes 开启后的恢复码，只在这次响应中显示。
type MfaEnableRes struct {
	RecoveryCodes []string `json:"recoveryCodes" dc:"10 个恢复码，每个只能用一次，服务端只保存哈希"`
}
