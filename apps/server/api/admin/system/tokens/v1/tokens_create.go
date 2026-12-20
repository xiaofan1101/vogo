package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type CreateReq struct {
	g.Meta `rejectId:"true" path:"/tokens/create" method:"post" tags:"API 管理" summary:"新增统一 Token；创建时明文仅返回一次"`
	Fields
}

type CreateRes struct {
	Id    int64  `json:"id,string"`
	Token string `json:"token,omitempty"`
}
