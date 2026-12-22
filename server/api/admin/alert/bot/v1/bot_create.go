package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type CreateReq struct {
	g.Meta `rejectId:"true" path:"/create" method:"post" tags:"告警机器人" summary:"新增告警机器人"`
	Fields
}

type CreateRes struct {
	Id int64 `json:"id,string"`
}
