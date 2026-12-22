package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type ActionReq struct {
	g.Meta `path:"/instances/action" method:"post" tags:"流程中心" summary:"按本人任务或专用管理权限办理流程"`
	ActionInput
}

type ActionRes struct{}
