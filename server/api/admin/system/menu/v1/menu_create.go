package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type CreateReq struct {
	g.Meta `rejectId:"true" path:"/create" method:"post" tags:"菜单管理" summary:"新增菜单"`
	Fields
}

// CreateRes 菜单编辑响应
type CreateRes struct{}
