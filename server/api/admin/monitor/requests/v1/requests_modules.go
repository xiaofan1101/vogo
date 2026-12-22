package v1

import (
	"github.com/gogf/gf/v2/frame/g"

	monitorapi "vogo/api/admin/monitor"
)

type ModulesReq struct {
	g.Meta `path:"/requests/modules" method:"get" tags:"可观测中心" summary:"获取请求模块排行"`
	monitorapi.MonitorRangeParams
}

type ModulesRes struct {
	Items []MonitorModuleItem `json:"items"`
}
