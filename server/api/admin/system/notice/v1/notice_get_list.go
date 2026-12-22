package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// GetListReq 通知公告列表请求
type GetListReq struct {
	Filters     string `json:"filters" v:"max-length:8192#common.filters_too_long" dc:"额外筛选条件 JSON；仅接受对应列表支持的字段，条件之间为 AND"`
	TargetType  string `json:"targetType" v:"in:all,users,depts,roles#notice.target_type_invalid"`
	CreatedFrom string `json:"createdFrom" v:"max-length:40#common.created_from_invalid"`
	CreatedTo   string `json:"createdTo" v:"max-length:40#common.created_to_invalid"`
	g.Meta      `path:"/list" method:"get" tags:"通知中心-发布通知" summary:"获取通知公告列表"`
	Page        int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize    int    `json:"pageSize" d:"10" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
	Title       string `json:"title" v:"max-length:128#notice.title_too_long"`
	Type        int    `json:"type"`
	Status      int    `json:"status"`
}

// GetListRes 通知公告列表响应
type GetListRes struct {
	Items []Item `json:"items"`
	Total int    `json:"total"`
}
