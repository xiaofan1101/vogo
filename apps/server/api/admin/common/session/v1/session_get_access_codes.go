package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// GetAccessCodesReq 获取权限码请求
type GetAccessCodesReq struct {
	g.Meta `path:"/codes" method:"get" tags:"认证" summary:"获取权限码"`
}

// GetAccessCodesRes 获取权限码响应 - 直接返回 []string 数组
type GetAccessCodesRes []string
