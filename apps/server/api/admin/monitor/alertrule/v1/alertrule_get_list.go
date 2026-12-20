package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type GetListReq struct {
	g.Meta   `path:"/alert-rules/list" method:"get" tags:"系统告警" summary:"获取告警规则"`
	Page     int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize int    `json:"pageSize" d:"20" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
	Status   int    `json:"status"`
	Metric   string `json:"metric" v:"max-length:64#monitor.metric_unsupported"`
	Name     string `json:"name" v:"max-length:128#monitor.rule_name_too_long"`
}

type GetListRes struct {
	Items []MonitorAlertRuleItem `json:"items"`
	Total int                    `json:"total"`
}
