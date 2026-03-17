package admin

import (
	"context"

	v1 "vogo/api/admin/v1"
)

var Menu = cMenu{}

type cMenu struct{}

// GetAllMenus 获取用户菜单树（第二期完善）
func (c *cMenu) GetAllMenus(ctx context.Context, req *v1.GetAllMenusReq) (res v1.GetAllMenusRes, err error) {
	return v1.GetAllMenusRes{}, nil
}
