package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// GetListReq 系统配置变更记录；key 为空时查看全部配置
type GetListReq struct {
	g.Meta        `path:"/changes" method:"get" tags:"系统配置管理" summary:"获取系统配置变更记录"`
	SortBy        string `json:"sortBy" v:"max-length:64#list_filter.order_invalid"`
	SortDirection string `json:"sortDirection" v:"max-length:4#list_filter.order_invalid"`
	Key           string `json:"key" v:"max-length:128#config.change_key_too_long"`
	Page          int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize      int    `json:"pageSize" d:"20" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
}

// GetListRes 系统配置变更记录响应
type GetListRes struct {
	Items []ChangeItem `json:"items"`
	Total int          `json:"total"`
}
