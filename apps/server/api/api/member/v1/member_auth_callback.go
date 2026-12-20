package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type AuthCallbackReq struct {
	g.Meta   `path:"/member/oauth/callback/{provider}/{appRef}" method:"get" tags:"会员认证" summary:"会员第三方授权回调"`
	Provider string `json:"provider" in:"path" v:"required|in:wechat_open,wechat_mp,qq,douyin,alipay,github,google#member_auth.authorization_failed|member_auth.authorization_failed"`
	AppRef   int64  `json:"appRef" in:"path" v:"required|min:1#member_auth.authorization_failed|member_auth.authorization_failed"`
	Code     string `json:"code" v:"max-length:8192#member_auth.authorization_failed"`
	AuthCode string `json:"auth_code" v:"max-length:8192#member_auth.authorization_failed"`
	State    string `json:"state" v:"max-length:100#member_auth.authorization_failed"`
	Entry    string `json:"entry" v:"max-length:43#member_auth.authorization_failed"`
	Error    string `json:"error" v:"max-length:256#member_auth.authorization_failed"`
}

type AuthCallbackRes struct{}
