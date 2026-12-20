package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type GetListReq struct {
	Filters       string `json:"filters" v:"max-length:8192#common.filters_too_long" dc:"额外筛选条件 JSON；仅接受对应列表支持的字段，条件之间为 AND"`
	SortBy        string `json:"sortBy" v:"max-length:64#list_filter.order_invalid"`
	SortDirection string `json:"sortDirection" v:"max-length:4#list_filter.order_invalid"`
	RequestId     string `json:"requestId" v:"max-length:200#sms.request_id_filter_too_long"`
	CreatedFrom   string `json:"createdFrom" v:"max-length:40#common.created_from_invalid"`
	CreatedTo     string `json:"createdTo" v:"max-length:40#common.created_to_invalid"`

	g.Meta       `path:"/log/list" method:"get" tags:"通知中心-短信" summary:"获取短信发送日志"`
	Page         int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize     int    `json:"pageSize" d:"10" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
	TemplateCode string `json:"templateCode" v:"max-length:64#sms.template_code_too_long"`
	Status       string `json:"status" v:"max-length:16#sms.log_status_too_long"`
	Phone        string `json:"phone" v:"max-length:32#sms.phone_too_long"`
	ExactTotal   bool   `json:"exactTotal" dc:"为 true 时总数数全（最多 10 秒，数不完仍返回 totalCapped）：页面拿到 totalCapped 后用同样的条件再请求一次，显示真实总数"`
}

type GetListRes struct {
	Items       []Item `json:"items"`
	Total       int    `json:"total"`
	TotalCapped bool   `json:"totalCapped" dc:"总数超过 10000 条时为 true：total 停在 10000，只能翻看前 10000 条"`
}
