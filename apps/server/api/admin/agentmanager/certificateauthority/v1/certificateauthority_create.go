package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type CreateReq struct {
	g.Meta `rejectId:"true" path:"/certificate-authorities/create" method:"post" tags:"Agent 管理" summary:"新增 mTLS CA"`
	Fields
}

type CreateRes struct {
	Id int64 `json:"id,string"`
}
