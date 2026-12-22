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
	// Hosts 是最近 1 小时上报过样本的各节点最新的一条样本（每台 Server 各自采集），按节点标识排序。
	Hosts []MonitorHostTrendItem `json:"hosts"`
}
