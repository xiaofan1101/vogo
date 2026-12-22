package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type GetListReq struct {
	g.Meta  `path:"/connections" method:"get" tags:"Agent 管理" summary:"Agent WebSocket 连接列表"`
	NodeIds []int64 `json:"nodeIds" v:"required|max-length:100|foreach|min:1#common.batch_ids_required|common.batch_limit||common.batch_id_invalid" dc:"要查连接的 Agent 节点编号，最多 100 个"`
}

type GetListRes struct {
	Items []Item `json:"items"`
}
