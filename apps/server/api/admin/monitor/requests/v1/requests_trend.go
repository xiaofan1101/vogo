package v1

import (
	"github.com/gogf/gf/v2/frame/g"

	monitorapi "vogo/api/admin/monitor"
)

type TrendReq struct {
	g.Meta `path:"/requests/trend" method:"get" tags:"可观测中心" summary:"获取请求趋势"`
	monitorapi.MonitorRangeParams
}

type TrendRes struct {
	Range string                    `json:"range"`
	Items []MonitorRequestTrendItem `json:"items"`
}
