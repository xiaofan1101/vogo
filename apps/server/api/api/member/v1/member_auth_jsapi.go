package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type AuthJSAPIReq struct {
	g.Meta `path:"/member/oauth/jsapi/code" method:"post" tags:"会员认证" summary:"支付宝 H5 授权码交换"`
	Entry  string `json:"entry" v:"required|length:43,43#member_auth.invalid_auth_request|member_auth.invalid_auth_request"`
	Code   string `json:"code" v:"required|max-length:8192#member_auth.invalid_auth_request|member_auth.invalid_auth_request"`
}

type AuthJSAPIRes struct {
	URL string `json:"url"`
}
