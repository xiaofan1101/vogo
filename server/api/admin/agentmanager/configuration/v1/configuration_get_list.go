package v1

import (
	"github.com/gogf/gf/v2/frame/g"

	agentmanagerapi "vogo/api/admin/agentmanager"
)

type GetListReq struct {
	g.Meta `path:"/configurations" method:"get" tags:"Agent 管理" summary:"Agent 配置列表"`
	agentmanagerapi.PageParams
	EnvironmentId int64  `json:"environmentId,string"`
	AgentType     string `json:"agentType" v:"in:task#agent.agent_type_invalid"`
	Status        string `json:"status" v:"in:disabled,enabled#common.status_invalid"`
}

type GetListRes struct {
	Items []Item `json:"items"`
	Total int    `json:"total"`
}
