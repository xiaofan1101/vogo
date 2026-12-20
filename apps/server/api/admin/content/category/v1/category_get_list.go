package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type GetListReq struct {
	g.Meta        `path:"/doc/category/list" method:"get" tags:"文档中心" summary:"获取文档分类列表"`
	SortBy        string `json:"sortBy" v:"max-length:64#list_filter.order_invalid"`
	SortDirection string `json:"sortDirection" v:"max-length:4#list_filter.order_invalid"`
	Page          int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize      int    `json:"pageSize" d:"100" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
	Keyword       string `json:"keyword" v:"max-length:100#common.keyword_too_long"`
	Status        int    `json:"status" d:"-1" v:"in:-1,1,2#common.status_invalid"`
}

type GetListRes struct {
	Items []Item `json:"items"`
	Total int    `json:"total"`
}
