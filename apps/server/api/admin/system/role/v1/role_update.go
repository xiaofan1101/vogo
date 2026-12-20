package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type UpdateReq struct {
	g.Meta `path:"/permissions/update" method:"post" tags:"角色管理" summary:"原子修改角色资料及四类权限，版本冲突返回 409"`
	Fields
	Id int64 `json:"id" v:"required|min:1#common.id_required|common.id_required"`
}

type UpdateRes struct{}
