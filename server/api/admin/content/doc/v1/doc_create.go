package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type CreateReq struct {
	g.Meta `rejectId:"true" path:"/doc/create" method:"post" tags:"文档中心" summary:"新增 Markdown 文档"`
	Fields
}

type CreateRes struct{}
