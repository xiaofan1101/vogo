package navigation

import (
	"context"

	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/api/admin/system/navigation/v1"
	"vogo/internal/consts"
)

// GetAllMenus 获取用户菜单树（前端动态路由用）
func (c *ControllerV1) GetAllMenus(ctx context.Context, req *v1.GetAllMenusReq) (res *v1.GetAllMenusRes, err error) {
	r := ghttp.RequestFromCtx(ctx)
	userId := r.GetCtxVar(consts.CtxKeyUserId).Int64()
	items, err := c.menuSvc.GetAllMenus(ctx, userId)
	if err != nil {
		return nil, err
	}
	itemsOut := v1.GetAllMenusRes(mapMenuItems(items))
	return &itemsOut, nil
}
