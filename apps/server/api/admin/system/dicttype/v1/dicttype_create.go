package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type CreateReq struct {
	g.Meta `rejectId:"true" path:"/create" method:"post" tags:"字典类型管理" summary:"新增字典类型" transaction:"service"`
	Fields
}

// CreateRes 字典类型编辑响应
type CreateRes struct{}
