package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type AppDeleteReq struct {
	g.Meta `path:"/developer/apps/delete" method:"post" tags:"开发者中心" summary:"删除自己的应用并撤销它的 Token" auth:"memberSession"`
	Id     int64 `json:"id" v:"required|min:1#common.id_required|common.id_required"`
}

type AppDeleteRes struct{}
