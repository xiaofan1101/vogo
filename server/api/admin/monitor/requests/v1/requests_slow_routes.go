package v1

import (
	"github.com/gogf/gf/v2/frame/g"

	monitorapi "vogo/api/admin/monitor"
)

type SlowRoutesReq struct {
	g.Meta `path:"/requests/slow" method:"get" tags:"可观测中心" summary:"获取慢接口排行"`
	monitorapi.MonitorRangeParams
}

type SlowRoutesRes struct {
	Items []MonitorSlowRouteItem `json:"items"`
}
