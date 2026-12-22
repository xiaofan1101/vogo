package v1

import "github.com/gogf/gf/v2/frame/g"

type AlertsReq struct {
	g.Meta      `path:"/login-log/alerts" method:"get" tags:"安全中心" summary:"查询会员异常登录"`
	Page        int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize    int    `json:"pageSize" d:"10" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
	Username    string `json:"username" v:"max-length:100#member.filter_too_long"`
	Ip          string `json:"ip" v:"max-length:64#monitor.ip_too_long"`
	AlertReason string `json:"alertReason" v:"in:device,location,both#member.login_result_filter_invalid" dc:"device 新设备，location 新地点，both 两者同时发生"`
	BeginTime   string `json:"beginTime" v:"max-length:40#common.created_from_invalid"`
	EndTime     string `json:"endTime" v:"max-length:40#common.created_to_invalid"`
}

type AlertItem struct {
	Id          int64  `json:"id,string"`
	AccountId   int64  `json:"accountId,string"`
	Username    string `json:"username"`
	AlertReason string `json:"alertReason"`
	Ip          string `json:"ip"`
	Location    string `json:"location"`
	Browser     string `json:"browser"`
	Os          string `json:"os"`
	LoginTime   string `json:"loginTime"`
}

type AlertsRes struct {
	TotalCapped   bool        `json:"totalCapped" dc:"总数超过 10000 条时为 true，仅限制翻页范围，统计仍覆盖全部筛选结果"`
	Items         []AlertItem `json:"items"`
	Total         int         `json:"total"`
	AccountCount  int         `json:"accountCount"`
	DeviceCount   int         `json:"deviceCount"`
	LocationCount int         `json:"locationCount"`
	BothCount     int         `json:"bothCount"`
}
