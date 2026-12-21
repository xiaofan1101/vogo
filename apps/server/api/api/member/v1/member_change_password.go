package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type ChangePasswordReq struct {
	g.Meta      `path:"/member/password/change" method:"post" tags:"会员中心" summary:"修改会员密码" auth:"memberSession"`
	OldPassword string `json:"oldPassword" v:"required|max-length:128#member.old_password_required|member.old_password_too_long"`
	NewPassword string `json:"newPassword" v:"required|max-length:128#member.new_password_required|member.new_password_too_long"`
}

type ChangePasswordRes struct{}
