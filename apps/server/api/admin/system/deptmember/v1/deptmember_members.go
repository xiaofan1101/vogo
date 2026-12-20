package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type MembersReq struct {
	g.Meta `path:"/dept/members" method:"get" tags:"部门管理" summary:"按组织范围查看本地及同步人员"`
	EmployeeQuery
}

type MembersRes struct {
	Items     []EmployeeItem `json:"items"`
	Total     int            `json:"total"`
	CanManage bool           `json:"canManage"`
}
