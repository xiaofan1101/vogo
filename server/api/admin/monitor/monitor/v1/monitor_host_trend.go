package v1

import (
	"github.com/gogf/gf/v2/frame/g"

	monitorapi "vogo/api/admin/monitor"
)

type HostTrendReq struct {
	g.Meta `path:"/hosts/trend" method:"get" tags:"可观测中心" summary:"获取主机历史趋势"`
	monitorapi.MonitorRangeParams
}

type HostTrendRes struct {
	Range string                 `json:"range"`
	Items []MonitorHostTrendItem `json:"items"`
}
