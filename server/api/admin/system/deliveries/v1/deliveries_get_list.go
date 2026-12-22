package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type GetListReq struct {
	g.Meta        `path:"/deliveries" method:"get" tags:"通知中心" summary:"分页查询本租户通知投递记录"`
	SortBy        string `json:"sortBy" v:"max-length:64#list_filter.order_invalid"`
	SortDirection string `json:"sortDirection" v:"max-length:4#list_filter.order_invalid"`
	Page          int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize      int    `json:"pageSize" d:"20" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
	Keyword       string `json:"keyword" v:"max-length:128#notification.keyword_too_long"`
	Channel       string `json:"channel" v:"in:email,sms,feishu,lark,wecom,dingtalk,telegram,webhook#notification.channel_unsupported"`
	Status        string `json:"status" v:"in:queued,sending,sent,failed,unknown,cancelled#notification.delivery_status_invalid"`
	CreatedFrom   string `json:"createdFrom" v:"max-length:40#common.created_from_invalid"`
	CreatedTo     string `json:"createdTo" v:"max-length:40#common.created_to_invalid"`
	NoticeId      int64  `json:"noticeId" v:"min:0#notification.notice_id_invalid"`
	ExactTotal    bool   `json:"exactTotal" dc:"为 true 时总数数全（最多 10 秒，数不完仍返回 totalCapped）：页面拿到 totalCapped 后用同样的条件再请求一次，显示真实总数"`
}

type GetListRes struct {
	Items       []NotificationDeliveryItem `json:"items"`
	Total       int                        `json:"total"`
	TotalCapped bool                       `json:"totalCapped" dc:"总数超过 10000 条时为 true：total 停在 10000，只能翻看前 10000 条"`
}
