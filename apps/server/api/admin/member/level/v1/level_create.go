package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type CreateReq struct {
	g.Meta `rejectId:"true" path:"/level/create" method:"post" tags:"会员等级" summary:"新增会员等级"`
	Fields
}

type CreateRes struct{}
