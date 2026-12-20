package menu

import (
	"context"

	"vogo/api/admin/system/menu/v1"
	"vogo/internal/service/system/protection"
)

// Create 新增菜单
func (c *ControllerV1) Create(ctx context.Context, req *v1.CreateReq) (res *v1.CreateRes, err error) {
	ctx, verifyErr := protection.Confirm(ctx, req.OperatorCode)
	if verifyErr != nil {
		return nil, verifyErr
	}
	err = c.menuSvc.Create(ctx, mapMenuCreateInput(req))
	return &v1.CreateRes{}, err
}
