package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type DelegationReq struct {
	g.Meta `path:"/delegation" method:"get" tags:"流程中心" summary:"查看本人的审批委托"`
}

type DelegationRes struct{ Delegation }
