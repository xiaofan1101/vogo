package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// DeptReq 批量调整用户部门请求
type DeptReq struct {
	g.Meta `path:"/dept" method:"post" tags:"用户管理" summary:"批量调整用户部门" transaction:"service"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#user.ids_required|common.batch_limit"`
	DeptId int64   `json:"deptId" v:"min:0#user.dept_invalid"`
}

// DeptRes 批量调整用户部门响应
type DeptRes struct{}
