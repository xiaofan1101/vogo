package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type CreateReq struct {
	g.Meta `rejectId:"true" path:"/create" method:"post" tags:"日志外发" summary:"新增日志外发目标"`
	Fields
}

type CreateRes struct {
	Id int64 `json:"id,string"`
}
