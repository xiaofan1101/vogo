package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type CreateReq struct {
	g.Meta `rejectId:"true" path:"/create" method:"post" tags:"代码生成" summary:"新增生成配置"`
	Fields
}

// CreateRes 返回记录ID
type CreateRes struct {
	Id int64 `json:"id,string"`
}
