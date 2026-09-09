package system

import "github.com/gogf/gf/v2/frame/g"

type IdentityEmployeesReq struct {
	g.Meta `path:"/identity-source/employees" method:"get" tags:"身份源" summary:"按部门范围查看同步员工与任职"`
	IdentityQuery
}
type IdentityEmployeesRes struct {
	Items     []EmployeeItem `json:"items"`
	Total     int            `json:"total"`
	CanManage bool           `json:"canManage"`
}
type IdentityEmployeePrimaryReq struct {
	g.Meta  `path:"/identity-source/employee-primary" method:"post" tags:"身份源" summary:"确认员工主部门，不改变后台授权"`
	Id      int64 `json:"id" v:"required|min:1"`
	Version int64 `json:"version" v:"required|min:1"`
	DeptId  int64 `json:"deptId" v:"min:0"`
}
type IdentityEmployeePrimaryRes struct{}
type IdentityEmployeeAssociateReq struct {
	g.Meta      `path:"/identity-source/employee-associate" method:"post" tags:"身份源" summary:"显式关联跨来源员工，不变更登录绑定"`
	FromId      int64 `json:"fromId" v:"required|min:1"`
	ToId        int64 `json:"toId" v:"required|min:1"`
	FromVersion int64 `json:"fromVersion" v:"required|min:1"`
	ToVersion   int64 `json:"toVersion" v:"required|min:1"`
}
type IdentityEmployeeAssociateRes struct{}
type IdentityOrganizationUnitsReq struct {
	g.Meta `path:"/identity-source/organization-units" method:"get" tags:"身份源" summary:"查看来源组织树与映射状态"`
	Id     int64 `json:"id" v:"required|min:1"`
}
type IdentityOrganizationUnitsRes struct {
	Items []IdentityOrgUnit `json:"items"`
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
	PrimaryMode       string               `json:"primaryMode"`
	Username          string               `json:"username"`
	DisplayName       string               `json:"displayName"`
	SourceName        string               `json:"sourceName"`
	EmploymentStatus  string               `json:"employmentStatus"`
	UserIds           []string             `json:"userIds"`
	Departments       []EmployeeDepartment `json:"departments"`
}
type IdentityOrgUnit struct {
	ExternalId       string `json:"externalId"`
	ParentExternalId string `json:"parentExternalId"`
	ExternalName     string `json:"externalName"`
	DeptId           int64  `json:"deptId,string"`
	Status           string `json:"status"`
}
