package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type CreateReq struct {
	g.Meta `rejectId:"true" path:"/create" method:"post" tags:"存储配置" summary:"新建或修改存储配置" transaction:"service"`
	Fields
}

// CreateRes 新建或修改存储配置响应
type CreateRes struct {
	Id int64 `json:"id,string"`
}
