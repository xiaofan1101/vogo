package menu

import (
	"context"

	"vogo/api/admin/system/menu/v1"
	"vogo/internal/service/system/protection"
)

// Update 修改菜单
func (c *ControllerV1) Update(ctx context.Context, req *v1.UpdateReq) (res *v1.UpdateRes, err error) {
	ctx, verifyErr := protection.Confirm(ctx, req.OperatorCode)
	if verifyErr != nil {
		return nil, verifyErr
	}
	err = c.menuSvc.Update(ctx, mapMenuUpdateInput(req))
	return &v1.UpdateRes{}, err
}
