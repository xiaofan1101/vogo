package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type IdentityAuthorizeReq struct {
	g.Meta `path:"/identity/authorize" method:"post" tags:"企业登录" summary:"开始企业授权登录"`
	Id     int64 `json:"id" v:"required|min:1#identity.source_required|identity.source_required"`
}

type IdentityAuthorizeRes struct {
	Url string `json:"url"`
}
