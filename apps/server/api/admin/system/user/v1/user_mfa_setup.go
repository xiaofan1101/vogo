package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// MfaSetupReq 开始绑定：生成新的密钥，确认一次动态码后才开启。
type MfaSetupReq struct {
	g.Meta `path:"/mfa/setup" method:"post" tags:"用户" summary:"开始绑定二次验证" transaction:"service"`
}

// MfaSetupRes 绑定用的密钥。
type MfaSetupRes struct {
	OtpauthUri string `json:"otpauthUri" dc:"验证器扫码用的 otpauth 链接"`
	Secret     string `json:"secret" dc:"无法扫码时手动输入的 Base32 密钥"`
	Issuer     string `json:"issuer" dc:"验证器里显示的发行方（系统名称）"`
	Account    string `json:"account" dc:"验证器里显示的账号（用户名@租户）"`
}
