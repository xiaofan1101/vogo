package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type UpdateReq struct {
	g.Meta         `path:"/agent-configurations/update" method:"post" tags:"任务中心" summary:"修改 Task Agent 配置"`
	Id             int64          `json:"id,string" v:"required#job.agent_config_id_required"`
	RouteStrategy  string         `json:"routeStrategy" v:"required|in:first,last,round_robin,random,consistent_hash,lfu,lru,failover,busyover,sharding_broadcast#job.route_strategy_required|job.route_strategy_invalid"`
	BlockStrategy  string         `json:"blockStrategy" v:"required|in:serial,discard_later,cover_early#job.block_strategy_required|job.block_strategy_invalid"`
	MaxConcurrency int            `json:"maxConcurrency" v:"min:1|max:100000#job.agent_max_concurrency_out_of_range|job.agent_max_concurrency_out_of_range"`
	Settings       map[string]any `json:"settings"`
}

type UpdateRes struct{}
