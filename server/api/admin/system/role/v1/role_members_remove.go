package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// MembersRemoveReq 把用户移出角色
type MembersRemoveReq struct {
	g.Meta       `path:"/members/remove" method:"post" tags:"角色管理" summary:"把用户移出角色"`
	OperatorCode string  `json:"operatorCode" v:"max-length:6#auth.mfa_code_incorrect" dc:"操作人验证器的 6 位动态码"`
	RoleId       int64   `json:"roleId" v:"required#role.role_required"`
	UserIds      []int64 `json:"userIds" v:"required|max-length:100#role.users_required|common.batch_limit"`
}

// MembersRemoveRes 把用户移出角色响应
type MembersRemoveRes struct{}
