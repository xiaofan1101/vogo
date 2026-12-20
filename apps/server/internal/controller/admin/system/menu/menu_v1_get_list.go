package menu

import (
	"context"

	"vogo/api/admin/system/menu/v1"
)

// GetList 获取菜单管理列表
func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (res *v1.GetListRes, err error) {
	items, err := c.menuSvc.List(ctx)
	if err != nil {
		return nil, err
	}
	itemsOut := v1.GetListRes(mapMenuListItems(items))
	return &itemsOut, nil
}
