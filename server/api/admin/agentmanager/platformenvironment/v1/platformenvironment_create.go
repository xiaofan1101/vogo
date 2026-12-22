package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type CreateReq struct {
	g.Meta `rejectId:"true" path:"/environments/create" method:"post" tags:"Agent 管理" summary:"平台新增运行环境"`
	Fields
}

type CreateRes struct {
	Id int64 `json:"id,string"`
}
