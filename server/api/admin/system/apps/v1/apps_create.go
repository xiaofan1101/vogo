package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type CreateReq struct {
	g.Meta `rejectId:"true" path:"/apps/create" method:"post" tags:"API 管理" summary:"新建自有应用"`
	Fields
	Status string `json:"status" v:"in:active,disabled#openapi.app_status_invalid"`
}

type CreateRes struct {
	Id int64 `json:"id,string"`
}
