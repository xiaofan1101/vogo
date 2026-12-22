package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type BindReq struct {
	g.Meta `path:"/identity-source/bind" method:"post" tags:"身份源" summary:"人工绑定或重新准入后台账号"`
	Id     int64 `json:"id" v:"required|min:1#identity.source_required|identity.source_required"`
	UserId int64 `json:"userId" v:"required|min:1#identity.account_required|identity.account_required"`
}

type BindRes struct{}
