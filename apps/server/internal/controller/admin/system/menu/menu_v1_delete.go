package menu

import (
	"context"

	"vogo/api/admin/system/menu/v1"
	"vogo/internal/service/system/protection"
)

// Delete 删除菜单
func (c *ControllerV1) Delete(ctx context.Context, req *v1.DeleteReq) (res *v1.DeleteRes, err error) {
	ctx, verifyErr := protection.Confirm(ctx, req.OperatorCode)
	if verifyErr != nil {
		return nil, verifyErr
	}
	err = c.menuSvc.Delete(ctx, req.Ids)
	return &v1.DeleteRes{}, err
}
