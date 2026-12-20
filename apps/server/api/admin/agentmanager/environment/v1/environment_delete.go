package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type DeleteReq struct {
	g.Meta `path:"/environments/delete" method:"post" tags:"Agent 管理" summary:"删除运行环境"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#agent.environment_required|common.batch_limit"`
}

type DeleteRes struct{}
