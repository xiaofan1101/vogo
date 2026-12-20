package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type UpdateReq struct {
	g.Meta `path:"/update" method:"post" tags:"套餐管理" summary:"修改套餐"`
	Fields
	Id string `json:"id" v:"required|max-length:32#common.id_required|tenant.package_id_too_long"`
}

// UpdateRes 套餐编辑响应
type UpdateRes struct{}
