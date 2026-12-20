package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type IdentityPasswordReq struct {
	g.Meta   `path:"/identity/password" method:"post" tags:"企业登录" summary:"LDAP/AD 登录"`
	Id       int64  `json:"id" v:"required|min:1#identity.source_required|identity.source_required"`
	Username string `json:"username" v:"required|length:1,64#auth.username_required|auth.username_too_long"`
	Password string `json:"password" v:"required|length:1,1024#auth.password_empty|identity.password_too_long"`
}

type IdentityPasswordRes LoginRes
