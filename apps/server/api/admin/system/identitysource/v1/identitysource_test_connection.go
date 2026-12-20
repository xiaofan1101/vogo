package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type TestConnectionReq struct {
	g.Meta   `path:"/identity-source/test" method:"post" tags:"身份源" summary:"检查协议配置、目录连接或 LDAP 账号" transaction:"service"`
	Id       int64  `json:"id" v:"required|min:1#identity.source_required|identity.source_required"`
	Username string `json:"username" v:"length:0,128#identity.test_username_too_long"`
	Password string `json:"password" v:"length:0,1024#identity.test_password_too_long"`
}

type TestConnectionRes struct {
	Message string `json:"message"`
}
