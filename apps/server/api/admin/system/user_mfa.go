package system

import "github.com/gogf/gf/v2/frame/g"

// UserMfaStatusReq 查看当前账号的二次验证状态。
type UserMfaStatusReq struct {
	g.Meta `path:"/mfa" method:"get" tags:"用户" summary:"查看当前账号的二次验证状态" transaction:"service"`
}

// UserMfaStatusRes 二次验证状态。
type UserMfaStatusRes struct {
	Enabled                bool   `json:"enabled" dc:"是否已开启"`
	Available              bool   `json:"available" dc:"账号能否使用二次验证；企业身份源账号为 false"`
	Required               bool   `json:"required" dc:"租户是否要求开启"`
	EnabledAt              string `json:"enabledAt" dc:"开启时间（UTC，RFC3339），未开启为空"`
	RecoveryCodesRemaining int    `json:"recoveryCodesRemaining" dc:"剩余可用的恢复码个数"`
}

// UserMfaSetupReq 开始绑定：生成新的密钥，确认一次动态码后才开启。
type UserMfaSetupReq struct {
	g.Meta `path:"/mfa/setup" method:"post" tags:"用户" summary:"开始绑定二次验证" transaction:"service"`
}

// UserMfaSetupRes 绑定用的密钥。
type UserMfaSetupRes struct {
	OtpauthUri string `json:"otpauthUri" dc:"验证器扫码用的 otpauth 链接"`
	Secret     string `json:"secret" dc:"无法扫码时手动输入的 Base32 密钥"`
	Issuer     string `json:"issuer" dc:"验证器里显示的发行方（系统名称）"`
	Account    string `json:"account" dc:"验证器里显示的账号（用户名@租户）"`
}

// UserMfaEnableReq 确认动态码并开启二次验证。
type UserMfaEnableReq struct {
	g.Meta `path:"/mfa/enable" method:"post" tags:"用户" summary:"开启二次验证" transaction:"service"`
	Code   string `json:"code" v:"required|max-length:16#user.mfa_code_required|user.mfa_code_format_invalid"`
}

// UserMfaEnableRes 开启后的恢复码，只在这次响应中显示。
type UserMfaEnableRes struct {
	RecoveryCodes []string `json:"recoveryCodes" dc:"10 个恢复码，每个只能用一次，服务端只保存哈希"`
}

// UserMfaDisableReq 关闭二次验证：当前密码加上动态码或恢复码。
type UserMfaDisableReq struct {
	g.Meta   `path:"/mfa/disable" method:"post" tags:"用户" summary:"关闭二次验证" transaction:"service"`
	Password string `json:"password" v:"required|max-length:128#user.current_password_required|auth.password_input_too_long"`
	Code     string `json:"code" v:"required|max-length:16#auth.mfa_code_required|auth.mfa_code_format_invalid"`
}

// UserMfaDisableRes 关闭二次验证响应。
type UserMfaDisableRes struct{}

// UserMfaRecoveryCodesReq 用动态码确认后重新生成恢复码，旧恢复码全部作废。
type UserMfaRecoveryCodesReq struct {
	g.Meta `path:"/mfa/recovery-codes" method:"post" tags:"用户" summary:"重新生成二次验证恢复码" transaction:"service"`
	Code   string `json:"code" v:"required|max-length:16#user.mfa_code_required|user.mfa_code_format_invalid"`
}

// UserMfaRecoveryCodesRes 新的恢复码，只在这次响应中显示。
type UserMfaRecoveryCodesRes struct {
	RecoveryCodes []string `json:"recoveryCodes" dc:"10 个恢复码，每个只能用一次，服务端只保存哈希"`
}

// UserMfaResetReq 管理员重置其他账号的二次验证。
type UserMfaResetReq struct {
	Password string `json:"password" v:"max-length:128#auth.password_input_too_long" dc:"操作人当前登录密码；企业身份源账号没有本地密码，留空"`
	g.Meta   `path:"/mfa/reset" method:"post" tags:"用户管理" summary:"重置用户的二次验证" transaction:"service"`
	Id       int64 `json:"id" v:"required|min:1#user.id_required|user.id_required"`
}

// UserMfaResetRes 重置二次验证响应。
type UserMfaResetRes struct{}
