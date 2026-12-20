package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type CreateReq struct {
	g.Meta `rejectId:"true" path:"/create" method:"post" tags:"部门管理" summary:"新增部门"`
	Fields
}

// CreateRes 部门编辑响应
type CreateRes struct{}
