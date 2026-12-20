package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type UpdateReq struct {
	g.Meta `path:"/tokens/update" method:"post" tags:"API 管理" summary:"修改统一 Token；创建时明文仅返回一次"`
	Fields
	Id int64 `json:"id" v:"required|min:1#common.id_required|common.id_required"`
}

type UpdateRes struct {
	Id    int64  `json:"id,string"`
	Token string `json:"token,omitempty"`
}
