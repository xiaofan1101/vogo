package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type GetListReq struct {
	g.Meta        `path:"/apps" method:"get" tags:"配置中心" summary:"配置应用列表"`
	SortBy        string `json:"sortBy" v:"max-length:64#list_filter.order_invalid"`
	SortDirection string `json:"sortDirection" v:"max-length:4#list_filter.order_invalid"`
	Page          int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize      int    `json:"pageSize" d:"20" v:"min:1|max:200#common.page_size_too_small|common.page_size_max_200"`
	Keyword       string `json:"keyword" v:"max-length:100#common.keyword_too_long"`
	Status        *int   `json:"status"`
}

type GetListRes struct {
	Items []Item `json:"items"`
	Total int    `json:"total"`
}
