package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type RotateReq struct {
	g.Meta `path:"/tokens/rotate" method:"post" tags:"API 管理" summary:"轮换 Token；旧凭证立即失效，新凭证仅返回一次"`
	Id     int64 `json:"id" v:"required|min:1#openapi.id_required|openapi.id_invalid"`
}

type RotateRes struct {
	Token string `json:"token"`
}
