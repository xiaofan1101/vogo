package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type UpdateReq struct {
	g.Meta `path:"/definitions/update" method:"post" tags:"流程中心" summary:"修改流程草稿和发起角色授权"`
	Fields
	ID int64 `json:"id" v:"required|min:1#common.id_required|common.id_required"`
}

type UpdateRes struct {
	ID int64 `json:"id,string"`
}
