package v1

import (
	"github.com/gogf/gf/v2/frame/g"

	monitorapi "vogo/api/admin/monitor"
)

type OverviewReq struct {
	g.Meta `path:"/overview" method:"get" tags:"可观测中心" summary:"获取监控大盘"`
	monitorapi.MonitorRangeParams
}

type OverviewRes struct {
	Range   string                 `json:"range"`
	Since   string                 `json:"since"`
	Until   string                 `json:"until"`
	Summary MonitorOverviewSummary `json:"summary"`
}
