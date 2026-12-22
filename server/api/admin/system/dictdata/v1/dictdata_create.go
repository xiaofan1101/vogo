package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type CreateReq struct {
	g.Meta `rejectId:"true" path:"/create" method:"post" tags:"字典数据管理" summary:"新增字典数据" transaction:"service"`
	Fields
}

// CreateRes 字典数据编辑响应
type CreateRes struct{}
