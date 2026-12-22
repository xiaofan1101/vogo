package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type AuthResumeReq struct {
	g.Meta `path:"/member/oauth/resume" method:"get" tags:"会员认证" summary:"Apple 回调恢复浏览器绑定"`
	Ticket string `json:"ticket" v:"required|length:43,43#member_auth.invalid_auth_request|member_auth.invalid_auth_request"`
}

type AuthResumeRes struct{}
