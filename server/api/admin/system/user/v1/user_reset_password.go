package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// ResetPasswordReq 重置密码请求
type ResetPasswordReq struct {
	g.Meta       `path:"/reset-password" method:"post" tags:"用户管理" summary:"重置用户密码" transaction:"service"`
	OperatorCode string  `json:"operatorCode" v:"max-length:6#auth.mfa_code_incorrect" dc:"操作人验证器的 6 位动态码"`
	Ids          []int64 `json:"ids" v:"required|max-length:20#user.ids_required|user.reset_password_too_many"`
	Password     string  `json:"password" v:"required|max-length:128#user.new_password_required|user.new_password_too_long"`
}

// ResetPasswordRes 重置密码响应
type ResetPasswordRes struct{}
