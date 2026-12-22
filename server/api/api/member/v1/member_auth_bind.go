package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type AuthBindReq struct {
	Verifier string `json:"verifier" v:"required|length:43,43#member_auth.invalid_auth_request|member_auth.invalid_auth_request"`
	g.Meta   `path:"/member/identities/bind/confirm" method:"post" tags:"会员认证" summary:"确认绑定第三方账号" auth:"memberSession"`
	Grant    string `json:"grant" v:"required|length:43,43#member_auth.reauthentication_required|member_auth.reauthentication_required"`
	NewGrant string `json:"newGrant" v:"required|length:43,43#member_auth.reauthentication_required|member_auth.reauthentication_required"`
}

type AuthBindRes = AuthEmptyRes
