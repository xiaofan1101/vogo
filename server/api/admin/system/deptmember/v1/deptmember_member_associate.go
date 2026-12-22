package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type MemberAssociateReq struct {
	g.Meta      `path:"/dept/member-associate" method:"post" tags:"部门管理" summary:"显式关联跨来源员工，不变更登录绑定"`
	FromId      int64 `json:"fromId" v:"required|min:1#identity.employee_required|identity.employee_required"`
	ToId        int64 `json:"toId" v:"required|min:1#identity.employee_required|identity.employee_required"`
	FromVersion int64 `json:"fromVersion" v:"required|min:1#identity.version_required|identity.version_invalid"`
	ToVersion   int64 `json:"toVersion" v:"required|min:1#identity.version_required|identity.version_invalid"`
}

type MemberAssociateRes struct{}
