package model

type EmployeeQuery struct {
	DeptId     int64  `json:"deptId,string"`
	DeptOnly   bool   `json:"deptOnly"`
	Unassigned bool   `json:"unassigned"`
	Pending    bool   `json:"pending"`
	Page       int    `json:"page"`
	PageSize   int    `json:"pageSize"`
	Keyword    string `json:"keyword"`
	SourceId   int64  `json:"sourceId,string"`
	Status     string `json:"status"`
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
