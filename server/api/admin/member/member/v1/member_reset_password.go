package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// ResetPasswordReq 重置会员密码请求。
type ResetPasswordReq struct {
	g.Meta   `path:"/reset-password" method:"post" tags:"会员管理" summary:"重置会员密码" transaction:"service"`
	Id       int64  `json:"id" v:"required#member.id_required"`
	Password string `json:"password" v:"required|max-length:128#member.new_password_required|member.new_password_too_long"`
}

type ResetPasswordRes struct{}
