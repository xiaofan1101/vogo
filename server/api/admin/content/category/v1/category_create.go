package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type CreateReq struct {
	g.Meta `rejectId:"true" path:"/doc/category/create" method:"post" tags:"文档管理" summary:"新增文档分类"`
	Fields
}

type CreateRes struct{}
