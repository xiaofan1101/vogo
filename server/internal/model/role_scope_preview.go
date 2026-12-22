package model

type RoleScopePreviewInput struct {
	UserId    int64
	DataScope int
	DeptIds   []int64
	// IncludeOutside 为 true 时部门清单列出操作人能看到的全部部门，范围外的标为 outside。
	IncludeOutside bool
}

// RoleScopePreview 只返回部门数和最多 RoleScopePreviewDeptLimit 个部门，不返回部门的完整编号集合。
type RoleScopePreview struct {
	UserId  string `json:"userId"`
	Account string `json:"account"`
	DeptId  string `json:"deptId"`
	// DeptName 是账号所属部门的名称；部门不在操作人范围内时为空。
	DeptName          string                 `json:"deptName"`
	CurrentScope      int                    `json:"currentScope"`
	ProposedScope     int                    `json:"proposedScope"`
	ProposedDeptTotal int                    `json:"proposedDeptTotal"`
	Departments       []RoleScopePreviewDept `json:"departments"`
	DepartmentTotal   int                    `json:"departmentTotal"`
	SelfIncluded      bool                   `json:"selfIncluded"`
}

// RoleScopePreviewDept 的 Reason：tenant 全部数据，base 按基础范围，extra 按补充部门，outside 不在范围内。
type RoleScopePreviewDept struct {
	Id     string `json:"id"`
	Name   string `json:"name"`
	Reason string `json:"reason"`
}
