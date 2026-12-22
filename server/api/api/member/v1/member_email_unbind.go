package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// EmailUnbindReq 解除邮箱：清空邮箱和验证状态，消费许可。
type EmailUnbindReq struct {
	g.Meta `path:"/member/email/unbind" method:"post" tags:"会员认证" summary:"解除邮箱" auth:"memberSession"`
	Grant  string `json:"grant" v:"required|length:43,43#member_auth.reauthentication_required|member_auth.reauthentication_required" dc:"解除邮箱（unbind_email）的再验证许可"`
}

type EmailUnbindRes = AuthEmptyRes
