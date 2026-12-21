package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type AuthLogoutReq struct {
	g.Meta `path:"/member/logout" method:"post" tags:"会员认证" summary:"退出当前服务端会员会话" auth:"memberSession"`
}

type AuthLogoutRes = AuthEmptyRes
