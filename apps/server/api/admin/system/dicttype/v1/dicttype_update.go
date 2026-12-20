package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type UpdateReq struct {
	g.Meta `path:"/update" method:"post" tags:"字典类型管理" summary:"修改字典类型" transaction:"service"`
	Fields
	Id int64 `json:"id" v:"required|min:1#common.id_required|common.id_required"`
}

// UpdateRes 字典类型编辑响应
type UpdateRes struct{}
