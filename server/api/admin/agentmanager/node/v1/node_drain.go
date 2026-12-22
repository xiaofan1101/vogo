package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type DrainReq struct {
	g.Meta   `path:"/nodes/drain" method:"post" tags:"Agent 管理" summary:"排空或恢复 Agent 节点"`
	Id       int64 `json:"id,string" v:"required#agent.node_id_required"`
	Draining bool  `json:"draining"`
}

type DrainRes struct{}
