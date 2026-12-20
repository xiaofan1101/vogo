package v1

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// LockReq 手动锁定用户请求
type LockReq struct {
	g.Meta      `path:"/lock" method:"post" tags:"用户管理" summary:"手动锁定用户"`
	Id          int64       `json:"id" v:"required#user.id_required"`
	LockedUntil *gtime.Time `json:"lockedUntil" v:"required#user.locked_until_required"`
}

// LockRes 手动锁定用户响应
type LockRes struct{}
