package v1

import "github.com/gogf/gf/v2/frame/g"

// MfaStatusReq 查询本人的二次验证状态。
type MfaStatusReq struct {
	g.Meta `path:"/member/mfa" method:"get" tags:"会员认证" summary:"本人二次验证状态"`
}
type MfaStatusRes struct {
	Required          bool `json:"required" dc:"账号或租户要求保留二次验证"`
	Enabled           bool `json:"enabled" dc:"已开启二次验证"`
	RecoveryCodesLeft int  `json:"recoveryCodesLeft" dc:"剩余可用的恢复码个数"`
}

// MfaSetupReq 开始绑定验证器：生成新的密钥，确认一次动态码后才开启。
type MfaSetupReq struct {
	g.Meta `path:"/member/mfa/setup" method:"post" tags:"会员认证" summary:"开始绑定二次验证"`
}
type MfaSetupRes struct {
	OtpauthUri string `json:"otpauthUri" dc:"验证器 App 扫码用的 otpauth 链接"`
	Secret     string `json:"secret" dc:"可手动输入验证器的密钥，只在这次响应里出现"`
	Issuer     string `json:"issuer"`
	Account    string `json:"account"`
}

// MfaEnableReq 用一次动态码确认绑定并开启二次验证。
type MfaEnableReq struct {
	g.Meta `path:"/member/mfa/enable" method:"post" tags:"会员认证" summary:"确认开启二次验证"`
	Code   string `json:"code" v:"required|max-length:16#member.mfa_authenticator_code_required|member.mfa_code_format_invalid"`
}

// MfaRecoveryCodesRes 返回新的恢复码，只显示这一次。
type MfaRecoveryCodesRes struct {
	RecoveryCodes []string `json:"recoveryCodes" dc:"恢复码明文，只显示这一次"`
}

// MfaDisableReq 关闭二次验证：提交一个动态码或恢复码。
type MfaDisableReq struct {
	g.Meta `path:"/member/mfa/disable" method:"post" tags:"会员认证" summary:"关闭二次验证"`
	Code   string `json:"code" v:"required|max-length:16#auth.mfa_code_required|auth.mfa_code_format_invalid"`
}

// MfaRecoveryCodesReq 用动态码确认后重新生成恢复码，旧的全部作废。
type MfaRecoveryCodesReq struct {
	g.Meta `path:"/member/mfa/recovery-codes" method:"post" tags:"会员认证" summary:"重新生成二次验证恢复码"`
	Code   string `json:"code" v:"required|max-length:16#member.mfa_authenticator_code_required|member.mfa_code_format_invalid"`
}

// MfaVerifyReq 是登录第二步：第一步返回的票据，加动态码或恢复码。
type MfaVerifyReq struct {
	g.Meta `path:"/member/mfa/verify" method:"post" tags:"会员认证" summary:"会员登录二次验证"`
	Ticket string `json:"ticket" v:"required|max-length:64#member.mfa_ticket_expired|member.mfa_ticket_expired"`
	Code   string `json:"code" v:"required|max-length:16#auth.mfa_code_required|auth.mfa_code_format_invalid"`
}
