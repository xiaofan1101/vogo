package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type GetListReq struct {
	g.Meta     `path:"/alert-incidents/list" method:"get" tags:"系统告警" summary:"获取告警事件"`
	Page       int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize   int    `json:"pageSize" d:"20" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
	Status     string `json:"status" v:"max-length:24#monitor.incident_status_invalid"`
	Metric     string `json:"metric" v:"max-length:64#monitor.metric_unsupported"`
	RuleId     int64  `json:"ruleId"`
	ExactTotal bool   `json:"exactTotal" dc:"为 true 时总数数全（最多 10 秒，数不完仍返回 totalCapped）：页面拿到 totalCapped 后用同样的条件再请求一次，显示真实总数"`
}

type GetListRes struct {
	Items       []MonitorAlertIncidentItem `json:"items"`
	Total       int                        `json:"total"`
	TotalCapped bool                       `json:"totalCapped" dc:"总数超过 10000 条时为 true：total 停在 10000，只能翻看前 10000 条"`
}
