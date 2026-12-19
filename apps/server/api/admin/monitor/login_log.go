package monitor

import "github.com/gogf/gf/v2/frame/g"

// LoginLogListReq 登录日志列表请求
type LoginLogListReq struct {
	g.Meta        `path:"/list" method:"get" tags:"登录日志管理" summary:"获取登录日志列表"`
	SortBy        string `json:"sortBy" v:"max-length:64#list_filter.order_invalid"`
	SortDirection string `json:"sortDirection" v:"max-length:4#list_filter.order_invalid"`
	Page          int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize      int    `json:"pageSize" d:"10" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
	Username      string `json:"username" v:"max-length:64#auth.username_too_long"`
	Ip            string `json:"ip" v:"max-length:64#monitor.ip_too_long"`
	Status        int    `json:"status"`
	BeginTime     string `json:"beginTime" v:"max-length:40#common.created_from_invalid"`
	EndTime       string `json:"endTime" v:"max-length:40#common.created_to_invalid"`
	ExactTotal    bool   `json:"exactTotal" dc:"为 true 时总数数全（最多 10 秒，数不完仍返回 totalCapped）：页面拿到 totalCapped 后用同样的条件再请求一次，显示真实总数"`
}

// LoginLogListRes 登录日志列表响应
type LoginLogListRes struct {
	Items       []LoginLogItem `json:"items"`
	Total       int            `json:"total"`
	TotalCapped bool           `json:"totalCapped" dc:"总数超过 10000 条时为 true：total 停在 10000，只能翻看前 10000 条"`
}

// LoginLogItem 登录日志项
type LoginLogItem struct {
	Id        int64  `json:"id,string"`
	Username  string `json:"username"`
	Ip        string `json:"ip"`
	Location  string `json:"location"`
	Browser   string `json:"browser"`
	Os        string `json:"os"`
	Status    int    `json:"status"`
	Msg       string `json:"msg"`
	LoginTime string `json:"loginTime"`
}
