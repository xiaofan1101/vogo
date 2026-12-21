package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type ScopePreviewReq struct {
	g.Meta    `path:"/scope-preview" method:"post" tags:"角色管理" summary:"预览角色数据范围与当前账号真实有效范围，不返回范围外记录"`
	UserId    int64   `json:"userId" v:"min:0#role_permission.preview_user_invalid"`
	DataScope int     `json:"dataScope" v:"required|in:1,2,3,4#role_permission.data_scope_required|role_permission.data_scope_invalid"`
	DeptIds   []int64 `json:"deptIds" v:"max-length:1000#role_permission.too_many_departments"`
	// IncludeOutside 为 true 时部门清单列出操作人能看到的全部部门，范围外的标为 outside。
	IncludeOutside bool `json:"includeOutside"`
}

// ScopePreviewRes 只返回部门数和最多 100 个部门（按排序），不返回部门的完整编号集合。
type ScopePreviewRes struct {
	UserId            string             `json:"userId"`
	Account           string             `json:"account"`
	DeptId            string             `json:"deptId"`
	DeptName          string             `json:"deptName" dc:"账号所属部门的名称，部门不在操作人范围内时为空"`
	CurrentScope      int                `json:"currentScope"`
	ProposedScope     int                `json:"proposedScope"`
	ProposedDeptTotal int                `json:"proposedDeptTotal" dc:"角色生效后能看到的部门数，只算操作人范围内的"`
	Departments       []ScopePreviewDept `json:"departments"`
	DepartmentTotal   int                `json:"departmentTotal" dc:"部门清单的总数，清单最多列 100 个"`
	SelfIncluded      bool               `json:"selfIncluded"`
}

// ScopePreviewDept 的 reason：tenant 全部数据，base 按基础范围，extra 按补充部门，outside 不在范围内。
type ScopePreviewDept struct {
	Id     string `json:"id"`
	Name   string `json:"name"`
	Reason string `json:"reason"`
}
