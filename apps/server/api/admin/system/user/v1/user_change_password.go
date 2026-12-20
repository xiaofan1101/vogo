package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// ChangePasswordReq 修改当前用户密码请求
type ChangePasswordReq struct {
	g.Meta      `path:"/change-password" method:"post" tags:"用户" summary:"修改当前用户密码" transaction:"service"`
	OldPassword string `json:"oldPassword" v:"required|max-length:128#user.old_password_required|user.old_password_too_long"`
	NewPassword string `json:"newPassword" v:"required|length:8,64#user.new_password_required|user.new_password_length"`
}

// ChangePasswordRes 修改当前用户密码响应
type ChangePasswordRes struct{}
