package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// UnlockScreenReq 锁屏解锁请求：由服务端核对当前账号的登录密码。
type UnlockScreenReq struct {
	g.Meta   `path:"/unlock" method:"post" tags:"认证" summary:"锁屏解锁" transaction:"service"`
	Password string `json:"password" v:"required|max-length:128#auth.login_password_required|auth.password_input_too_long"`
}

// UnlockScreenRes 锁屏解锁响应
type UnlockScreenRes struct{}
