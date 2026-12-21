package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type TokenDeleteReq struct {
	g.Meta `path:"/developer/apps/tokens/delete" method:"post" tags:"开发者中心" summary:"撤销自己应用的一把 Token" auth:"memberSession"`
	Id     int64 `json:"id" v:"required|min:1#openapi.id_required|openapi.id_invalid"`
}

type TokenDeleteRes struct{}
