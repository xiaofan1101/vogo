package v1

import "github.com/gogf/gf/v2/frame/g"

type MatchAgentsReq struct {
	g.Meta        `path:"/jobs/match-agents" method:"post" tags:"任务中心" summary:"按任务配置统计可匹配的在线 Agent"`
	EnvironmentId int64             `json:"environmentId,string" v:"required#job.environment_id_required"`
	HandlerType   string            `json:"handlerType" v:"required|in:http,python,go#job.handler_type_required|job.handler_type_invalid"`
	AgentSelector map[string]string `json:"agentSelector" v:"max-length:20#job.agent_selector_too_many"`
	Script        string            `json:"script" v:"max-length:64#job.script_name_invalid"`
	ParamNames    []string          `json:"paramNames" v:"max-length:64|foreach|max-length:64#job.handler_params_invalid||job.handler_params_invalid" dc:"仅脚本参数名，包含加密参数名，不接收参数值"`
}

type MatchAgentsRes struct {
	Matched int `json:"matched" dc:"符合环境、心跳、能力、标签和脚本要求的节点数，不考虑瞬时空闲槽位"`
}
