package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type UpdateReq struct {
	g.Meta `path:"/apis/update" method:"post" tags:"API 管理" summary:"注册、分组或调整开放接口发布状态"`
	Fields
	Id int64 `json:"id" v:"required|min:1#common.id_required|common.id_required"`
}

type UpdateRes struct {
	Id int64 `json:"id,string"`
}
