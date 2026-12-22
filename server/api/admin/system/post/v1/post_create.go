package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type CreateReq struct {
	g.Meta `rejectId:"true" path:"/create" method:"post" tags:"岗位管理" summary:"新增岗位"`
	Fields
}

// CreateRes 岗位编辑响应
type CreateRes struct{}
