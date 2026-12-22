package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type CreateReq struct {
	g.Meta `rejectId:"true" path:"/identity-source/create" method:"post" tags:"身份源" summary:"新增身份源与角色映射"`
	Fields
}

type CreateRes struct {
	Id int64 `json:"id,string"`
}
