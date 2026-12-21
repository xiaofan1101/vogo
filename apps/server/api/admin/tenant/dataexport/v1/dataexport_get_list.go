package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// GetListReq 本租户数据导出记录列表请求
type GetListReq struct {
	g.Meta        `path:"/list" method:"get" tags:"数据导出" summary:"获取本租户的数据导出记录"`
	SortBy        string `json:"sortBy" v:"max-length:64#list_filter.order_invalid"`
	SortDirection string `json:"sortDirection" v:"max-length:4#list_filter.order_invalid"`
	Page          int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize      int    `json:"pageSize" d:"10" v:"min:1|max:50#common.page_size_too_small|common.page_size_max_50"`
}

// GetListRes 本租户数据导出记录列表响应
type GetListRes struct {
	Items []Item `json:"items"`
	Total int    `json:"total"`
	// RetentionDays 是导出文件的保留天数（系统参数 export.retentionDays，1～90），页面说明里展示。
	RetentionDays int `json:"retentionDays"`
	// HasUnfinished 表示本租户有排队或执行中的导出（不只看这一页），页面据此禁用「新建」并定时刷新。
	HasUnfinished bool `json:"hasUnfinished"`
}
