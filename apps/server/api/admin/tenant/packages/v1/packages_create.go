package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type CreateReq struct {
	g.Meta `rejectId:"true" path:"/create" method:"post" tags:"套餐管理" summary:"新增套餐"`
	Fields
}

// CreateRes 套餐编辑响应
type CreateRes struct{}
