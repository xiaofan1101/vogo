package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type VerifyContactReq struct {
	g.Meta   `path:"/verify-contact" method:"post" tags:"个人中心" summary:"确认本人联系方式" transaction:"service"`
	Channel  string `json:"channel" v:"required|in:email,sms|max-length:5#user.security_unavailable|user.security_unavailable|user.security_unavailable"`
	Code     string `json:"code" v:"required|length:6,6#auth.reset_code_invalid|auth.reset_code_invalid"`
	Password string `json:"password" v:"required|max-length:128#auth.login_password_required|auth.password_input_too_long" dc:"本人当前登录密码，仅支持本地账号"`
}

type VerifyContactRes struct{}
