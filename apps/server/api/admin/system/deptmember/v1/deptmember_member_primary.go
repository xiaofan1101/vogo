package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type MemberPrimaryReq struct {
	g.Meta  `path:"/dept/member-primary" method:"post" tags:"部门管理" summary:"设置人员组织归属，不改变账号授权"`
	Id      int64 `json:"id" v:"required|min:1#identity.employee_required|identity.employee_required"`
	Version int64 `json:"version" v:"required|min:1#identity.version_required|identity.version_invalid"`
	DeptId  int64 `json:"deptId" v:"min:0#identity.dept_invalid"`
}

type MemberPrimaryRes struct{}
