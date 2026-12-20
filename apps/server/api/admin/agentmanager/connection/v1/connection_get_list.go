package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type GetListReq struct {
	g.Meta `path:"/connections" method:"get" tags:"Agent 管理" summary:"Agent WebSocket 连接列表"`
}

type GetListRes struct {
	Items []Item `json:"items"`
}
