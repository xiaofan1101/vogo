package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type CreateReq struct {
	g.Meta `rejectId:"true" path:"/menu/create" method:"post" tags:"会员菜单" summary:"新增会员菜单"`
	Fields
}

type CreateRes struct {
	Id int64 `json:"id,string"`
}
