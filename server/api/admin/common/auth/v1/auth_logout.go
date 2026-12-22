package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// LogoutReq 退出登录请求
type LogoutReq struct {
	g.Meta `path:"/logout" method:"post" tags:"认证" summary:"退出登录" transaction:"service"`
}

// LogoutRes 退出登录响应
type LogoutRes struct{}
