package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type UpdateReq struct {
	g.Meta `path:"/group/update" method:"post" tags:"会员分组" summary:"修改会员分组"`
	Fields
	Id int64 `json:"id" v:"required|min:1#common.id_required|member.record_id_invalid"`
}

type UpdateRes struct {
	Id int64 `json:"id,string"`
}
