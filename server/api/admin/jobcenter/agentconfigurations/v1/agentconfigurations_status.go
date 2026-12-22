package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type StatusReq struct {
	g.Meta  `path:"/agent-configurations/status" method:"post" tags:"任务中心" summary:"启停调度策略"`
	Ids     []int64 `json:"ids" v:"required|max-length:100#job.agent_config_select_required|common.batch_limit"`
	Enabled bool    `json:"enabled"`
}

type StatusRes struct{}
