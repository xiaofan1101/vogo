package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type RevokeReq struct {
	g.Meta       `path:"/identity-source/revoke" method:"post" tags:"身份源" summary:"撤销身份绑定"`
	OperatorCode string `json:"operatorCode" v:"max-length:6#auth.mfa_code_incorrect" dc:"操作人验证器的 6 位动态码"`
	Id           int64  `json:"id" v:"required|min:1#identity.source_required|identity.source_required"`
}

type RevokeRes struct{}
