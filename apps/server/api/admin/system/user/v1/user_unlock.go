package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// UnlockReq 解除用户登录锁定请求
type UnlockReq struct {
	g.Meta `path:"/unlock" method:"post" tags:"用户管理" summary:"解除用户登录锁定"`
	Id     int64 `json:"id" v:"required#user.id_required"`
}

// UnlockRes 解除用户登录锁定响应
type UnlockRes struct{}
