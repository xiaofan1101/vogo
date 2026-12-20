package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type StatusReq struct {
	g.Meta  `path:"/nodes/status" method:"post" tags:"Agent 管理" summary:"启停 Agent 节点" transaction:"service"`
	Ids     []int64 `json:"ids" v:"required|max-length:100#agent.node_required|common.batch_limit"`
	Enabled bool    `json:"enabled"`
}

type StatusRes struct{}
