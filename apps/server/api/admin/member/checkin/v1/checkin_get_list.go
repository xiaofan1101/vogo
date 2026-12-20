package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type GetListReq struct {
	Filters       string `json:"filters" v:"max-length:8192#common.filters_too_long" dc:"额外筛选条件 JSON；仅接受对应列表支持的字段，条件之间为 AND"`
	SortBy        string `json:"sortBy" v:"max-length:64#list_filter.order_invalid"`
	SortDirection string `json:"sortDirection" v:"max-length:4#list_filter.order_invalid"`
	CreatedFrom   string `json:"createdFrom" v:"max-length:40#member.checkin_from_invalid" dc:"签到时间下界（含），带时区的 RFC3339 时间戳"`
	CreatedTo     string `json:"createdTo" v:"max-length:40#member.checkin_to_invalid" dc:"签到时间上界（不含），带时区的 RFC3339 时间戳"`
	g.Meta        `path:"/checkin/list" method:"get" tags:"会员签到" summary:"获取会员签到记录"`
	Page          int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize      int    `json:"pageSize" d:"20" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
	MemberId      int64  `json:"memberId"`
	BeginDate     string `json:"beginDate" v:"max-length:40#member.checkin_begin_date_invalid"`
	EndDate       string `json:"endDate" v:"max-length:40#member.checkin_end_date_invalid"`
	ExactTotal    bool   `json:"exactTotal" dc:"为 true 时总数数全（最多 10 秒，数不完仍返回 totalCapped）：页面拿到 totalCapped 后用同样的条件再请求一次，显示真实总数"`
}

type GetListRes struct {
	Items       []Item `json:"items"`
	Total       int    `json:"total"`
	TotalCapped bool   `json:"totalCapped" dc:"总数超过 10000 条时为 true：total 停在 10000，只能翻看前 10000 条"`
}
