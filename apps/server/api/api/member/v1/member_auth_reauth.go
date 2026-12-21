package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type AuthReauthReq struct {
	g.Meta   `path:"/member/security/reauth/password" method:"post" tags:"会员认证" summary:"当前会员密码再验证" auth:"memberSession"`
	Password string `json:"password" v:"required|max-length:128#auth.password_empty|auth.password_input_too_long"`
	Action   string `json:"action" v:"required|in:bind,unbind,bind_phone,change_phone,unbind_phone,set_password,change_email,unbind_email,delete_account#member_auth.invalid_auth_request|member_auth.invalid_auth_action"`
}

type AuthReauthRes = AuthGrantRes
