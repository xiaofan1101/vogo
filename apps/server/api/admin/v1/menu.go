package v1

import "github.com/gogf/gf/v2/frame/g"

// GetAllMenusReq 获取所有菜单请求
type GetAllMenusReq struct {
	g.Meta `path:"/admin/menu/all" method:"get" tags:"菜单" summary:"获取用户菜单树"`
}

// GetAllMenusRes 菜单列表响应（第二期完善，暂时返回空数组）
type GetAllMenusRes []interface{}
