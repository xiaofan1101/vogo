package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// MfaSetupReq 开始绑定验证器：生成新的密钥，确认一次动态码后才开启。
type MfaSetupReq struct {
	g.Meta `path:"/member/mfa/setup" method:"post" tags:"会员认证" summary:"开始绑定二次验证" auth:"memberSession"`
}

type MfaSetupRes struct {
	OtpauthUri string `json:"otpauthUri" dc:"验证器 App 扫码用的 otpauth 链接"`
	Secret     string `json:"secret" dc:"可手动输入验证器的密钥，只在这次响应里出现"`
	Issuer     string `json:"issuer"`
	Account    string `json:"account"`
}
