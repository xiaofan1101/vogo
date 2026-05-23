package platform

import (
	"context"

	v1 "vogo/api/admin/platform"
	"vogo/internal/service"
)

var App = cApp{}

type cApp struct{}

func (c *cApp) List(ctx context.Context, req *v1.AppListReq) (res *v1.AppListRes, err error) {
	return service.App().List(ctx, req)
}

func (c *cApp) Edit(ctx context.Context, req *v1.AppEditReq) (res *v1.AppEditRes, err error) {
	err = service.App().Edit(ctx, req)
	return
}

func (c *cApp) Delete(ctx context.Context, req *v1.AppDeleteReq) (res *v1.AppDeleteRes, err error) {
	err = service.App().Delete(ctx, req.Ids)
	return
}

func (c *cApp) Status(ctx context.Context, req *v1.AppStatusReq) (res *v1.AppStatusRes, err error) {
	err = service.App().SetStatus(ctx, req.Id, req.Status)
	return
}
