package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type CreateReq struct {
	g.Meta `rejectId:"true" path:"/apis/create" method:"post" tags:"API 管理" summary:"注册、分组或调整开放接口发布状态"`
	Fields
}

type CreateRes struct {
	Id int64 `json:"id,string"`
}
