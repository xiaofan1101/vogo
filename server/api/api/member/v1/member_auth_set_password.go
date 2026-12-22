package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type AuthSetPasswordReq struct {
	g.Meta   `path:"/member/password/set" method:"post" tags:"会员认证" summary:"无本地密码会员设置密码" auth:"memberSession"`
	Grant    string `json:"grant" v:"required|length:43,43#member_auth.reauthentication_required|member_auth.reauthentication_required"`
	Password string `json:"password" v:"required|max-length:128#auth.password_empty|auth.password_input_too_long"`
}

type AuthSetPasswordRes = AuthEmptyRes
