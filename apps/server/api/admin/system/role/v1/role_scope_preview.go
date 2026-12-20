package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type ScopePreviewReq struct {
	g.Meta    `path:"/scope-preview" method:"post" tags:"角色管理" summary:"预览角色数据范围与当前账号真实有效范围，不返回范围外记录"`
	UserId    int64   `json:"userId" v:"min:0#role_permission.preview_user_invalid"`
	DataScope int     `json:"dataScope" v:"required|in:1,2,3,4#role_permission.data_scope_required|role_permission.data_scope_invalid"`
	DeptIds   []int64 `json:"deptIds" v:"max-length:1000#role_permission.too_many_departments"`
}

type ScopePreviewRes struct {
	UserId          string   `json:"userId"`
	Account         string   `json:"account"`
	DeptId          string   `json:"deptId"`
	CurrentScope    int      `json:"currentScope"`
	CurrentDeptIds  []string `json:"currentDeptIds"`
	ProposedScope   int      `json:"proposedScope"`
	ProposedDeptIds []string `json:"proposedDeptIds"`
	SelfIncluded    bool     `json:"selfIncluded"`
}
