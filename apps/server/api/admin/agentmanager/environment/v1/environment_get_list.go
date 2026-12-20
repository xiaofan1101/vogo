package v1

import (
	"github.com/gogf/gf/v2/frame/g"

	agentmanagerapi "vogo/api/admin/agentmanager"
)

type GetListReq struct {
	g.Meta        `path:"/environments" method:"get" tags:"Agent 管理" summary:"运行环境列表"`
	SortBy        string `json:"sortBy" v:"max-length:64#list_filter.order_invalid"`
	SortDirection string `json:"sortDirection" v:"max-length:4#list_filter.order_invalid"`
	agentmanagerapi.PageParams
	Keyword string `json:"keyword" v:"max-length:100#common.keyword_too_long"`
	Status  string `json:"status" v:"in:disabled,enabled#common.status_invalid"`
}

type GetListRes struct {
	Items []agentmanagerapi.RuntimeEnvironmentItem `json:"items"`
	Total int                                      `json:"total"`
}
