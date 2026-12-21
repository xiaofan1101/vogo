package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type AppReq struct {
	g.Meta `path:"/developer/apps/detail" method:"get" tags:"开发者中心" summary:"开发者自己的一个应用" auth:"memberSession"`
	Id     int64 `json:"id" v:"required|min:1#common.id_required|common.id_required"`
}

type AppRes struct {
	AppItem
}
