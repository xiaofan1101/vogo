package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type AuthRegisterReq struct {
	g.Meta `path:"/member/oauth/register/confirm" method:"post" tags:"会员认证" summary:"确认首次第三方注册"`
	AuthCompleteBody
}

type AuthRegisterRes = AuthCompleteRes
