package system

import (
	"context"

	"github.com/gogf/gf/v2/net/ghttp"

	v1 "vogo/api/admin/system"
	"vogo/internal/consts"
	systemservice "vogo/internal/service/system"
)

var Menu = cMenu{}

type cMenu struct{}

// GetAllMenus 获取用户菜单树（前端动态路由用）
func (c *cMenu) GetAllMenus(ctx context.Context, req *v1.GetAllMenusReq) (res v1.GetAllMenusRes, err error) {
	r := ghttp.RequestFromCtx(ctx)
	userId := r.GetCtxVar(consts.CtxKeyUserId).Int64()
	items, err := systemservice.Menu().GetAllMenus(ctx, userId)
	if err != nil {
		return nil, err
	}
	return mapMenuItems(items), nil
}

// List 获取菜单管理列表
func (c *cMenu) List(ctx context.Context, req *v1.MenuListReq) (res v1.MenuListRes, err error) {
	items, err := systemservice.Menu().List(ctx)
	if err != nil {
		return nil, err
	}
	return mapMenuListItems(items), nil
}

// Edit 创建或更新菜单
func (c *cMenu) Edit(ctx context.Context, req *v1.MenuEditReq) (res *v1.MenuEditRes, err error) {
	err = systemservice.Menu().Edit(ctx, mapMenuEditInput(req))
	return &v1.MenuEditRes{}, err
}

// Delete 删除菜单
func (c *cMenu) Delete(ctx context.Context, req *v1.MenuDeleteReq) (res *v1.MenuDeleteRes, err error) {
	err = systemservice.Menu().Delete(ctx, req.Ids)
	return &v1.MenuDeleteRes{}, err
}

// SetStatus 修改菜单状态
func (c *cMenu) SetStatus(ctx context.Context, req *v1.MenuStatusReq) (res *v1.MenuStatusRes, err error) {
	err = systemservice.Menu().SetStatus(ctx, req.Ids, req.Status)
	return &v1.MenuStatusRes{}, err
}

// Sort 调整同级菜单顺序
func (c *cMenu) Sort(ctx context.Context, req *v1.MenuSortReq) (res *v1.MenuSortRes, err error) {
	err = systemservice.Menu().Sort(ctx, req.Pid, req.Ids)
	return &v1.MenuSortRes{}, err
}
