package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type GetListReq struct {
	g.Meta `path:"/app-tokens" method:"get" tags:"API 管理" summary:"查询一个应用的 API Token；不返回摘要或明文"`
	AppId  int64 `json:"appId" v:"required|min:1#openapi.app_id_required|openapi.app_id_required"`
}

type GetListRes struct {
	Items []Item `json:"items"`
}
