package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type UpdateReq struct {
	g.Meta `path:"/identity-source/update" method:"post" tags:"身份源" summary:"修改身份源与角色映射"`
	Fields
	Id int64 `json:"id,string" v:"required|min:1#common.id_required|common.id_required"`
}

type UpdateRes struct {
	Id int64 `json:"id,string"`
}
