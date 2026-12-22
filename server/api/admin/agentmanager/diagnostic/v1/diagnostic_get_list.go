package v1

import (
	"github.com/gogf/gf/v2/frame/g"

	agentmanagerapi "vogo/api/admin/agentmanager"
)

type GetListReq struct {
	g.Meta        `path:"/diagnostics" method:"get" tags:"Agent 管理" summary:"Agent 性能诊断数据"`
	SortBy        string `json:"sortBy" v:"max-length:64#list_filter.order_invalid"`
	SortDirection string `json:"sortDirection" v:"max-length:4#list_filter.order_invalid"`
	agentmanagerapi.PageParams
	EnvironmentId int64  `json:"environmentId,string"`
	NodeId        int64  `json:"nodeId,string"`
	AgentType     string `json:"agentType" v:"in:task#agent.agent_type_invalid"`
	CollectedFrom string `json:"collectedFrom" v:"max-length:40#agent.collected_from_invalid"`
	CollectedTo   string `json:"collectedTo" v:"max-length:40#agent.collected_to_invalid"`
	ExactTotal    bool   `json:"exactTotal" dc:"为 true 时总数数全（最多 10 秒，数不完仍返回 totalCapped）：页面拿到 totalCapped 后用同样的条件再请求一次，显示真实总数"`
}

type GetListRes struct {
	Items       []Item `json:"items"`
	Total       int    `json:"total"`
	TotalCapped bool   `json:"totalCapped" dc:"总数超过 10000 条时为 true：total 停在 10000，只能翻看前 10000 条"`
}
