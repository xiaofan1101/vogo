package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type GetOneReq struct {
	g.Meta `path:"/alert-incidents/detail" method:"get" tags:"系统告警" summary:"获取告警事件详情"`
	Id     int64 `json:"id" v:"required#monitor.incident_id_required"`
}

type GetOneRes struct {
	Item MonitorAlertIncidentItem `json:"item"`
}
