package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// GetListReq 菜单管理列表请求（后台管理用）
type GetListReq struct {
	g.Meta `path:"/list" method:"get" tags:"菜单管理" summary:"获取菜单管理树"`
}

// GetListRes 菜单管理列表响应（树结构）
type GetListRes []ListItem
