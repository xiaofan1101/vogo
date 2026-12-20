package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// GetListReq 会员列表请求。
type GetListReq struct {
	Filters       string `json:"filters" v:"max-length:8192#common.filters_too_long" dc:"额外筛选条件 JSON；仅接受对应列表支持的字段，条件之间为 AND"`
	SortBy        string `json:"sortBy" v:"max-length:64#list_filter.order_invalid"`
	SortDirection string `json:"sortDirection" v:"max-length:4#list_filter.order_invalid"`
	g.Meta        `path:"/list" method:"get" tags:"会员管理" summary:"获取会员列表" transaction:"service"`
	Page          int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize      int    `json:"pageSize" d:"10" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
	Keyword       string `json:"keyword" v:"max-length:100#common.keyword_too_long"`
	Status        int    `json:"status" d:"-1"`
	LevelId       int64  `json:"levelId"`
	GroupId       int64  `json:"groupId"`
	ExactTotal    bool   `json:"exactTotal" dc:"为 true 时总数数全（最多 10 秒，数不完仍返回 totalCapped）：页面拿到 totalCapped 后用同样的条件再请求一次，显示真实总数"`
}

// GetListRes 会员列表响应。
type GetListRes struct {
	SearchableFields []string `json:"searchableFields"`
	Items            []Item   `json:"items"`
	Total            int      `json:"total"`
	TotalCapped      bool     `json:"totalCapped" dc:"总数超过 10000 条时为 true：total 停在 10000，只能翻看前 10000 条"`
}
