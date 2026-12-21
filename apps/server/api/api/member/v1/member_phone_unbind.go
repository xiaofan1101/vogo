package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type PhoneUnbindReq struct {
	g.Meta `path:"/member/phone/unbind" method:"post" tags:"会员认证" summary:"解绑登录手机号" auth:"memberSession"`
	Grant  string `json:"grant" v:"required|length:43,43#member_auth.reauthentication_required|member_auth.reauthentication_required"`
}

type PhoneUnbindRes = AuthEmptyRes
