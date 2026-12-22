package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// MembersAddReq 把用户加入角色
type MembersAddReq struct {
	g.Meta  `path:"/members/add" method:"post" tags:"角色管理" summary:"把用户加入角色"`
	RoleId  int64   `json:"roleId" v:"required#role.role_required"`
	UserIds []int64 `json:"userIds" v:"required|max-length:100#role.users_required|common.batch_limit"`
}

// MembersAddRes 把用户加入角色响应
type MembersAddRes struct{}
