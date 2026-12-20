package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type ApproveReq struct {
	g.Meta `path:"/nodes/approve" method:"post" tags:"Agent 管理" summary:"批准待审核 Agent 节点"`
	Id     int64 `json:"id,string" v:"required#agent.node_id_required"`
}

type ApproveRes struct{}
