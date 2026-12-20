package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type IdentityCallbackReq struct {
	g.Meta `path:"/identity/callback" method:"post" tags:"企业登录" summary:"消费一次性授权回调"`
	Code   string `json:"code" v:"required|length:1,4096#identity.callback_invalid|identity.callback_invalid"`
	State  string `json:"state" v:"required|length:64,64#identity.callback_invalid|identity.callback_invalid"`
}

type IdentityCallbackRes LoginRes
