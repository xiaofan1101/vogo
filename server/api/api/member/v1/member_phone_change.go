package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type PhoneChangeReq struct {
	g.Meta `path:"/member/phone/change" method:"post" tags:"会员认证" summary:"换绑已验证登录手机号" auth:"memberSession"`
	PhoneChangeBody
}

type PhoneChangeRes = AuthEmptyRes
