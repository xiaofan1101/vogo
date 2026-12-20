package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type CreateReq struct {
	g.Meta `rejectId:"true" path:"/create" method:"post" tags:"用户管理" summary:"新增用户" transaction:"service"`
	Fields
}

// CreateRes 用户编辑响应
type CreateRes struct{}
