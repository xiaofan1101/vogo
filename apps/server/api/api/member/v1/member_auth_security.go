package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type AuthSecurityReq struct {
	g.Meta `path:"/member/security" method:"get" tags:"会员认证" summary:"本人可用登录凭据" auth:"memberSession"`
}

type AuthSecurityRes struct {
	HasLocalPassword bool           `json:"hasLocalPassword"`
	PhoneID          int64          `json:"phoneId,string"`
	Phone            string         `json:"phone"`
	Identities       []AuthIdentity `json:"identities"`
}
