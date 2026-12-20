package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type UpdateReq struct {
	g.Meta `path:"/update" method:"post" tags:"存储配置" summary:"新建或修改存储配置" transaction:"service"`
	Fields
	Id int64 `json:"id" v:"required|min:1#common.id_required|common.id_required"`
}

// UpdateRes 新建或修改存储配置响应
type UpdateRes struct {
	Id int64 `json:"id,string"`
}
