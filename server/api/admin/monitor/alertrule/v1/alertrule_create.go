package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type CreateReq struct {
	g.Meta `rejectId:"true" path:"/alert-rules/create" method:"post" tags:"系统告警" summary:"新增告警规则"`
	Fields
}

type CreateRes struct {
	Id int64 `json:"id,string"`
}
