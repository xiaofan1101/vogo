package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type UpdateReq struct {
	g.Meta `path:"/update" method:"post" tags:"代码生成" summary:"修改生成配置"`
	Fields
	Id int64 `json:"id" v:"required|min:1#common.id_required|common.id_required"`
}

// UpdateRes 返回记录ID
type UpdateRes struct {
	Id int64 `json:"id,string"`
}
