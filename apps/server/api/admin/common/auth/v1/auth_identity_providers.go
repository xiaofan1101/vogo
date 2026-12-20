package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type IdentityProvidersReq struct {
	g.Meta `path:"/identity/providers" method:"get" tags:"企业登录" summary:"当前租户可用身份源"`
}

type IdentityProvidersRes []IdentityPublicProvider
