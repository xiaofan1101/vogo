package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type AuthAppleCallbackReq struct {
	g.Meta `path:"/member/oauth/callback/apple/{appRef}" method:"post" mime:"application/x-www-form-urlencoded" tags:"会员认证" summary:"Apple 表单回调"`
	AppRef int64  `json:"appRef" in:"path" v:"required|min:1#member_auth.authorization_failed|member_auth.authorization_failed"`
	State  string `json:"state" v:"required|length:43,43#member_auth.authorization_failed|member_auth.authorization_failed"`
	Code   string `json:"code" v:"max-length:8192#member_auth.authorization_failed"`
}

type AuthAppleCallbackRes struct{}
