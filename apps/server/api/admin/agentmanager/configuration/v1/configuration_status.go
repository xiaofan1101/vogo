package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type StatusReq struct {
	g.Meta  `path:"/configurations/status" method:"post" tags:"Agent 管理" summary:"启停 Agent 配置"`
	Ids     []int64 `json:"ids" v:"required|max-length:100#agent.configuration_required|common.batch_limit"`
	Enabled bool    `json:"enabled"`
}

type StatusRes struct{}
