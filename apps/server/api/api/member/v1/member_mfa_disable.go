package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// MfaDisableReq 关闭二次验证：提交一个动态码或恢复码。
type MfaDisableReq struct {
	g.Meta `path:"/member/mfa/disable" method:"post" tags:"会员认证" summary:"关闭二次验证" auth:"memberSession"`
	Code   string `json:"code" v:"required|max-length:16#auth.mfa_code_required|auth.mfa_code_format_invalid"`
}

type MfaDisableRes = AuthEmptyRes
