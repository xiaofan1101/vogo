package jobcenter

import "github.com/gogf/gf/v2/frame/g"

type TaskEnvironmentOption struct {
	Id               int64  `json:"id,string"`
	Code             string `json:"code"`
	Name             string `json:"name"`
	IsDefault        bool   `json:"isDefault"`
	TrustedExecution bool   `json:"trustedExecution"`
}

type TaskEnvironmentOptionsReq struct {
	g.Meta `path:"/environments/options" method:"get" tags:"任务中心" summary:"Task Agent 运行环境选项"`
}

type TaskEnvironmentOptionsRes struct {
	Items []TaskEnvironmentOption `json:"items"`
}

type TaskAgentConfigurationItem struct {
	AuditInfo
	Id               int64          `json:"id,string"`
	EnvironmentId    int64          `json:"environmentId,string"`
	EnvironmentCode  string         `json:"environmentCode"`
	EnvironmentName  string         `json:"environmentName"`
	RouteStrategy    string         `json:"routeStrategy"`
	BlockStrategy    string         `json:"blockStrategy"`
	MaxConcurrency   int            `json:"maxConcurrency"`
	TrustedExecution bool           `json:"trustedExecution"`
	Settings         map[string]any `json:"settings"`
	Revision         int64          `json:"revision,string"`
	Status           string         `json:"status"`
}

type TaskAgentConfigurationListReq struct {
	Filters string `json:"filters" v:"max-length:8192#common.filters_too_long" dc:"额外筛选条件 JSON；仅接受对应列表支持的字段，条件之间为 AND"`
	g.Meta  `path:"/agent-configurations" method:"get" tags:"任务中心" summary:"Task Agent 配置列表"`
	PageReq
	EnvironmentId int64  `json:"environmentId,string"`
	Status        string `json:"status" v:"in:disabled,enabled#common.status_invalid"`
}

type TaskAgentConfigurationListRes struct {
	Items []TaskAgentConfigurationItem `json:"items"`
	Total int                          `json:"total"`
}

type TaskAgentConfigurationSaveReq struct {
	g.Meta           `path:"/agent-configurations/save" method:"post" tags:"任务中心" summary:"保存 Task Agent 配置"`
	Id               int64          `json:"id,string" v:"required#job.agent_config_id_required"`
	RouteStrategy    string         `json:"routeStrategy" v:"required|in:first,last,round_robin,random,consistent_hash,lfu,lru,failover,busyover,sharding_broadcast#job.route_strategy_required|job.route_strategy_invalid"`
	BlockStrategy    string         `json:"blockStrategy" v:"required|in:serial,discard_later,cover_early#job.block_strategy_required|job.block_strategy_invalid"`
	MaxConcurrency   int            `json:"maxConcurrency" v:"min:1|max:100000#job.agent_max_concurrency_out_of_range|job.agent_max_concurrency_out_of_range"`
	TrustedExecution bool           `json:"trustedExecution"`
	Settings         map[string]any `json:"settings"`
}

type TaskAgentConfigurationSaveRes struct{}

type TaskAgentConfigurationStatusReq struct {
	g.Meta  `path:"/agent-configurations/status" method:"post" tags:"任务中心" summary:"启停 Task Agent 配置"`
	Ids     []int64 `json:"ids" v:"required|max-length:100#job.agent_config_select_required|common.batch_limit"`
	Enabled bool    `json:"enabled"`
}

type TaskAgentConfigurationStatusRes struct{}
