package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type UpdateReq struct {
	g.Meta `path:"/delegation/update" method:"post" tags:"流程中心" summary:"设置本人的限时审批委托，不转移已有任务"`
	Delegation
}

type UpdateRes struct{}
