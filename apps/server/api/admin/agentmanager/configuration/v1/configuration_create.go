package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type CreateReq struct {
	g.Meta `rejectId:"true" path:"/configurations/create" method:"post" tags:"Agent 管理" summary:"新增 Agent 配置"`
	Fields
}

type CreateRes struct {
	Id int64 `json:"id,string"`
}
