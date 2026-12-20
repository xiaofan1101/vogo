package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type CreateReq struct {
	g.Meta `rejectId:"true" path:"/permissions/create" method:"post" tags:"角色管理" summary:"原子新增角色资料及四类权限，版本冲突返回 409"`
	Fields
}

type CreateRes struct{}
