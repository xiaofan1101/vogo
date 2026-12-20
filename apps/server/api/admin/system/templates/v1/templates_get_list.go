package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type GetListReq struct {
	g.Meta        `path:"/templates" method:"get" tags:"通知中心" summary:"分页查询消息模板"`
	SortBy        string `json:"sortBy" v:"max-length:64#list_filter.order_invalid"`
	SortDirection string `json:"sortDirection" v:"max-length:4#list_filter.order_invalid"`
	Keyword       string `json:"keyword" v:"max-length:128#notification.keyword_too_long"`
	Status        int    `json:"status" v:"in:0,1,2#common.status_invalid"`
	Page          int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize      int    `json:"pageSize" d:"20" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
}

type GetListRes struct {
	Items []NotificationMessageTemplate `json:"items"`
	Total int                           `json:"total"`
}
