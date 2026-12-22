package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type UpdateReq struct {
	g.Meta `path:"/update" method:"post" tags:"日志外发" summary:"修改日志外发目标"`
	Fields
	Id int64 `json:"id,string" v:"required|min:1#common.id_required|common.id_required"`
}

type UpdateRes struct {
	Id int64 `json:"id,string"`
}
