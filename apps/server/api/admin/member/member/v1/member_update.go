package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type UpdateReq struct {
	g.Meta `path:"/update" method:"post" tags:"会员管理" summary:"修改会员" transaction:"service"`
	Fields
	Id int64 `json:"id" v:"required|min:1#common.id_required|common.id_required"`
}

type UpdateRes struct{}
