package v1

import (
	"github.com/gogf/gf/v2/frame/g"

	agentmanagerapi "vogo/api/admin/agentmanager"

	"vogo/api/admin/common"
)

type GetListReq struct {
	g.Meta `path:"/diagnostics" method:"get" tags:"Agent 管理" summary:"Agent 性能诊断数据"`
	common.LargeListQuery
	SortBy        string `json:"sortBy" v:"max-length:64#list_filter.order_invalid"`
	SortDirection string `json:"sortDirection" v:"max-length:4#list_filter.order_invalid"`
	agentmanagerapi.PageParams
	EnvironmentId int64  `json:"environmentId,string"`
	NodeId        int64  `json:"nodeId,string"`
	AgentType     string `json:"agentType" v:"in:task#agent.agent_type_invalid"`
	CollectedFrom string `json:"collectedFrom" v:"max-length:40#agent.collected_from_invalid"`
	CollectedTo   string `json:"collectedTo" v:"max-length:40#agent.collected_to_invalid"`
}

type GetListRes struct {
	Items       []Item `json:"items"`
	Total       int    `json:"total"`
	TotalCapped bool   `json:"totalCapped" dc:"总数超过 10000 条时为 true：total 停在 10000，页面再带 exactTotal 请求真实总数"`
}
