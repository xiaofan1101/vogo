package v1

type EmployeeQuery struct {
	DeptId     int64  `json:"deptId,string" v:"min:0#identity.dept_invalid"`
	DeptOnly   bool   `json:"deptOnly" dc:"指定 deptId 时默认包含所有下级部门，设为 true 仅查本部门"`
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
