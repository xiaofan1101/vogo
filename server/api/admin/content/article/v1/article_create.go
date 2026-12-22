package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type CreateReq struct {
	g.Meta `rejectId:"true" path:"/article/create" method:"post" tags:"文章管理" summary:"新增文章"`
	Fields
}

type CreateRes struct{}
