package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type UpdateReq struct {
	g.Meta `path:"/certificate-authorities/update" method:"post" tags:"Agent 管理" summary:"修改 mTLS CA"`
	Fields
	Id int64 `json:"id,string" v:"required|min:1#common.id_required|common.id_required"`
}

type UpdateRes struct {
	Id int64 `json:"id,string"`
}
