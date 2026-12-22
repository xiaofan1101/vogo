package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type CreateReq struct {
	g.Meta `rejectId:"true" path:"/definitions/create" method:"post" tags:"流程中心" summary:"新增流程草稿和发起角色授权"`
	Fields
}

type CreateRes struct {
	ID int64 `json:"id,string"`
}
