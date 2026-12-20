package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type UpdateReq struct {
	g.Meta `path:"/doc/category/update" method:"post" tags:"文档中心" summary:"修改文档分类"`
	Fields
	Id int64 `json:"id" v:"required|min:1#common.id_required|common.id_required"`
}

type UpdateRes struct{}
