package system

import "github.com/gogf/gf/v2/frame/g"

type DeptMembersReq struct {
	g.Meta `path:"/dept/members" method:"get" tags:"部门管理" summary:"按组织范围查看本地及同步人员"`
	EmployeeQuery
}
type DeptMembersRes struct {
	Items     []EmployeeItem `json:"items"`
	Total     int            `json:"total"`
	CanManage bool           `json:"canManage"`
}
type DeptMemberPrimaryReq struct {
	g.Meta  `path:"/dept/member-primary" method:"post" tags:"部门管理" summary:"设置人员组织归属，不改变账号授权"`
	Id      int64 `json:"id" v:"required|min:1#identity.employee_required|identity.employee_required"`
	Version int64 `json:"version" v:"required|min:1#identity.version_required|identity.version_invalid"`
	DeptId  int64 `json:"deptId" v:"min:0#identity.dept_invalid"`
}
type DeptMemberPrimaryRes struct{}
type DeptMemberAssociateReq struct {
	g.Meta      `path:"/dept/member-associate" method:"post" tags:"部门管理" summary:"显式关联跨来源员工，不变更登录绑定"`
	FromId      int64 `json:"fromId" v:"required|min:1#identity.employee_required|identity.employee_required"`
	ToId        int64 `json:"toId" v:"required|min:1#identity.employee_required|identity.employee_required"`
	FromVersion int64 `json:"fromVersion" v:"required|min:1#identity.version_required|identity.version_invalid"`
	ToVersion   int64 `json:"toVersion" v:"required|min:1#identity.version_required|identity.version_invalid"`
}
type DeptMemberAssociateRes struct{}

type EmployeeQuery struct {
	DeptId     int64  `json:"deptId,string" v:"min:0#identity.dept_invalid"`
	Unassigned bool   `json:"unassigned"`
	Pending    bool   `json:"pending"`
	Page       int    `json:"page" v:"min:0#identity.page_invalid"`
	PageSize   int    `json:"pageSize" v:"min:0|max:100#identity.page_size_invalid|common.page_size_max_100"`
	Keyword    string `json:"keyword" v:"length:0,128#identity.keyword_too_long"`
	SourceId   int64  `json:"sourceId,string" v:"min:0#identity.source_invalid"`
	Status     string `json:"status" v:"in:,active,disabled,missing#identity.employee_status_invalid"`
}

type EmployeeDepartment struct {
	IdentityId     int64  `json:"identityId,string"`
	SourceId       int64  `json:"sourceId,string"`
	SourceName     string `json:"sourceName"`
	ExternalDeptId string `json:"externalDeptId"`
	DeptId         int64  `json:"deptId,string"`
	DeptName       string `json:"deptName"`
	Status         string `json:"status"`
}
type EmployeeItem struct {
	Id                int64                `json:"id,string"`
	Version           int64                `json:"version"`
	PrimaryIdentityId int64                `json:"primaryIdentityId,string"`
	PrimaryDeptId     int64                `json:"primaryDeptId,string"`
	Local             bool                 `json:"local"`
	PrimaryMode       string               `json:"primaryMode"`
	Username          string               `json:"username"`
	DisplayName       string               `json:"displayName"`
	SourceName        string               `json:"sourceName"`
	EmploymentStatus  string               `json:"employmentStatus"`
	UserId            int64                `json:"userId,string"`
	Departments       []EmployeeDepartment `json:"departments"`
}
