package v1

import (
	"github.com/gogf/gf/v2/frame/g"

	agentmanagerapi "vogo/api/admin/agentmanager"
)

type GetListReq struct {
	SortBy        string `json:"sortBy" v:"max-length:64#list_filter.order_invalid"`
	SortDirection string `json:"sortDirection" v:"max-length:4#list_filter.order_invalid"`
	g.Meta        `path:"/environments" method:"get" tags:"Agent 管理" summary:"平台运行环境列表"`
	TenantId      string `json:"tenantId" v:"required|max-length:32#agent.tenant_required|common.tenant_id_too_long"`
	agentmanagerapi.PageParams
	Keyword string `json:"keyword" v:"max-length:100#common.keyword_too_long"`
	Status  string `json:"status" v:"in:disabled,enabled#common.status_invalid"`
}

type GetListRes struct {
	Items []agentmanagerapi.RuntimeEnvironmentItem `json:"items"`
	Total int                                      `json:"total"`
}
