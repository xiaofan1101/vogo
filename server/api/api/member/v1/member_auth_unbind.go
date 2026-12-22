package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type AuthUnbindReq struct {
	g.Meta     `path:"/member/identities/unbind" method:"post" tags:"会员认证" summary:"解绑第三方账号" auth:"memberSession"`
	Grant      string `json:"grant" v:"required|length:43,43#member_auth.reauthentication_required|member_auth.reauthentication_required"`
	IdentityID int64  `json:"identityId" v:"required|min:1#member.identity_required|member.identity_required"`
}

type AuthUnbindRes = AuthEmptyRes
