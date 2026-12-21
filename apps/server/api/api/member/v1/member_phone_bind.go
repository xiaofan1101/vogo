package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type PhoneBindReq struct {
	g.Meta `path:"/member/phone/bind" method:"post" tags:"会员认证" summary:"绑定已验证登录手机号" auth:"memberSession"`
	PhoneChangeBody
}

type PhoneBindRes = AuthEmptyRes
