package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// GetAllMenusReq 获取用户菜单树请求（前端动态路由用）
type GetAllMenusReq struct {
	g.Meta `path:"/all" method:"get" tags:"菜单" summary:"获取用户菜单树"`
}

// GetAllMenusRes 用户菜单树响应
type GetAllMenusRes []MenuItem
