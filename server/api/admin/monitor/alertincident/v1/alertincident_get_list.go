package v1

import (
	"github.com/gogf/gf/v2/frame/g"

	"vogo/api/admin/common"
)

type GetListReq struct {
	g.Meta `path:"/alert-incidents/list" method:"get" tags:"系统告警" summary:"获取告警事件"`
	common.LargeListQuery
	Page     int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize int    `json:"pageSize" d:"20" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
	Status   string `json:"status" v:"max-length:24#monitor.incident_status_invalid"`
	Metric   string `json:"metric" v:"max-length:64#monitor.metric_unsupported"`
	RuleId   int64  `json:"ruleId"`
}

type GetListRes struct {
	Items       []MonitorAlertIncidentItem `json:"items"`
	Total       int                        `json:"total"`
	TotalCapped bool                       `json:"totalCapped" dc:"总数超过 10000 条时为 true：total 停在 10000，页面再带 exactTotal 请求真实总数"`
}
