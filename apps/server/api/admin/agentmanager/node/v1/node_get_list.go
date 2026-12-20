package v1

import (
	"github.com/gogf/gf/v2/frame/g"

	agentmanagerapi "vogo/api/admin/agentmanager"
)

type GetListReq struct {
	g.Meta        `path:"/nodes" method:"get" tags:"Agent 管理" summary:"Agent 节点列表"`
	SortBy        string `json:"sortBy" v:"max-length:64#list_filter.order_invalid"`
	SortDirection string `json:"sortDirection" v:"max-length:4#list_filter.order_invalid"`
	agentmanagerapi.PageParams
	Keyword       string `json:"keyword" v:"max-length:100#common.keyword_too_long"`
	EnvironmentId int64  `json:"environmentId,string"`
	AgentType     string `json:"agentType" v:"in:task#agent.agent_type_invalid"`
	Status        string `json:"status" v:"in:pending,online,offline,draining,disabled,revoked#common.status_invalid"`
}

type GetListRes struct {
	Items []Item `json:"items"`
	Total int    `json:"total"`
}
