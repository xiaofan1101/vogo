package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type AuthEntryReq struct {
	g.Meta `path:"/member/oauth/entry" method:"get" tags:"会员认证" summary:"中央登录域建立浏览器绑定"`
	Ticket string `json:"ticket" v:"required|length:43,43#member_auth.invalid_auth_request|member_auth.invalid_auth_request"`
}

type AuthEntryRes struct{}
