package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// MfaDisableReq 关闭二次验证：动态码或恢复码，本地账号还需当前密码。
type MfaDisableReq struct {
	g.Meta   `path:"/mfa/disable" method:"post" tags:"用户" summary:"关闭二次验证" transaction:"service"`
	Password string `json:"password" v:"max-length:128#auth.password_input_too_long" dc:"本地账号的当前密码"`
	Code     string `json:"code" v:"required|max-length:16#auth.mfa_code_required|auth.mfa_code_format_invalid"`
}

// MfaDisableRes 关闭二次验证响应。
type MfaDisableRes struct{}
