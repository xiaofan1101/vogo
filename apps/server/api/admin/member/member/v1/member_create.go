package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type CreateReq struct {
	g.Meta `rejectId:"true" path:"/create" method:"post" tags:"会员管理" summary:"新增会员" transaction:"service"`
	Fields
}

type CreateRes struct{}
