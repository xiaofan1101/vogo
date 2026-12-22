package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type ResolveReq struct {
	g.Meta `path:"/alert-incidents/resolve" method:"post" tags:"系统告警" summary:"解决告警事件"`
	AlertIncidentActionParams
}

type ResolveRes struct{}
