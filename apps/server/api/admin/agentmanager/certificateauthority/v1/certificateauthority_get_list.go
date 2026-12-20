package v1

import (
	"github.com/gogf/gf/v2/frame/g"

	agentmanagerapi "vogo/api/admin/agentmanager"
)

type GetListReq struct {
	g.Meta        `path:"/certificate-authorities" method:"get" tags:"Agent 管理" summary:"mTLS CA 列表"`
	SortBy        string `json:"sortBy" v:"max-length:64#list_filter.order_invalid"`
	SortDirection string `json:"sortDirection" v:"max-length:4#list_filter.order_invalid"`
	agentmanagerapi.PageParams
	EnvironmentId int64  `json:"environmentId,string"`
	Status        string `json:"status" v:"in:disabled,enabled,revoked#common.status_invalid"`
}

type GetListRes struct {
	Items []Item `json:"items"`
	Total int    `json:"total"`
}
